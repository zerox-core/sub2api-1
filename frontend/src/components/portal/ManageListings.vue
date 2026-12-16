<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { cents, money } from '@/mock/store'
import { marketKey } from '@/composables/usePortalMarket'
import * as api from '@/api/portalEcosystem'
import { ref, computed, inject, watch } from 'vue'
import Sheet from '@/components/assets/AssetSheet.vue'

const { t, locale } = useI18n()
const market = inject(marketKey)!
const { preview, series, sealed, listed: activeListings, listings, busy } = market
const floors = ref<Record<string, number>>({})
if (!preview) {
  watch(listings, () => {
    const codes = new Set([...sealed.value, ...activeListings.value].map(c => series.value[c.sku]?.code))
    for (const code of codes) {
      if (!code) continue
      void api.getOrderbook(code).then(book => {
        floors.value[code] = book.pricing.floor_cents
      }).catch(market.report)
    }
  }, { immediate: true })
}
defineEmits<{ close: [] }>()

type PriceMode = 'quick' | 'floor' | 'relative' | 'fixed'

const listed = ref(false)
const mode = ref<PriceMode>('quick')
const price = ref(10)
const percent = ref(0)
const ids = ref<number[]>([])
const info = ref('')
const customNotice = ref('')
const confirmLowPrice = ref(false)

const isZh = computed(() => locale.value === 'zh' || locale.value.startsWith('zh'))
const rows = computed(() => (listed.value ? activeListings.value : sealed.value))

watch(listed, () => {
  ids.value = []
  info.value = ''
  customNotice.value = ''
  confirmLowPrice.value = false
})

watch([mode, price, percent, ids], () => {
  confirmLowPrice.value = false
})

function skuFloor(sku: number) {
  if (!preview) return floors.value[series.value[sku].code] ?? 0
  return preview.book(sku)[0]?.price ?? series.value[sku].floor
}

function quote(sku: number) {
  const floor = skuFloor(sku)
  if (!preview && !floor && mode.value !== 'fixed') return 0
  if (mode.value === 'quick') return Math.max(1, floor - 1)
  if (mode.value === 'floor') return floor
  if (mode.value === 'relative') return Math.max(1, Math.round(floor * (1 + percent.value / 100)))
  return cents(price.value)
}

const hasLowPriceRisk = computed(() =>
  ids.value.some((id) => {
    const card = rows.value.find((c) => c.id === id)
    if (!card) return false
    const floor = skuFloor(card.sku)
    return floor > 0 && quote(card.sku) < Math.round(floor * 0.7)
  })
)

async function apply(remove = false) {
  customNotice.value = ''
  if (!remove && hasLowPriceRisk.value && !confirmLowPrice.value) {
    confirmLowPrice.value = true
    return
  }
  const prices = ids.value.map((id) => quote(rows.value.find((c) => c.id === id)!.sku))
  const action = remove ? 'remove' : listed.value ? 'reprice' : 'list'
  if (!preview) {
    if (!remove && prices.some(price => !Number.isSafeInteger(price) || price < 1)) {
      info.value = 'invalidPrice'
      return
    }
    const selected = ids.value.map(id => rows.value.find(c => c.id === id)!)
    const listingIds = selected.map(card => listings.value.find(l => l.card_id === card.id)?.id)
    if (listed.value && listingIds.some(id => !id)) return
    const ok = await market.mutate(() => {
      if (remove) return listingIds.length === 1
        ? api.cancelListing(listingIds[0]!)
        : api.batchCancelListings({ listing_ids: listingIds as number[] })
      if (listed.value) return api.batchReprice(listingIds.map((id, i) => ({
        listing_id: id!, price_cents: prices[i],
      })))
      return api.batchListCards({
        items: selected.map((card, i) => ({
          card_id: card.id, sku_code: series.value[card.sku].code, price_cents: prices[i],
        })),
        confirm_low_price: confirmLowPrice.value,
      })
    }, t('portal.updated'))
    if (!ok) return
  } else if (!preview.manage(ids.value, action, prices)) {
    info.value = 'invalidPrice'
    return
  }
  ids.value = []
  confirmLowPrice.value = false
  info.value = 'updated'
}

async function delistAll() {
  if (!preview) {
    if (await market.mutate(() => api.batchCancelListings({ all: true }), t('portal.updated'))) {
      ids.value = []
      info.value = 'updated'
    }
    return
  }
  const allIds = preview.listed.map((c) => c.id)
  if (!allIds.length) return
  const count = allIds.length
  preview.manage(allIds, 'remove', allIds.map(() => 0))
  ids.value = []
  info.value = ''
  customNotice.value = isZh.value
    ? `已一键下架全部 ${count} 笔在售挂单，卡片已安全退回封存库存。`
    : `Delisted all ${count} active listings and returned cards to sealed vault.`
}

function sell(id: number) {
  preview?.simulateSale(id)
  ids.value = ids.value.filter((i) => i !== id)
  info.value = 'sold'
  customNotice.value = ''
}
</script>
<template>
  <Sheet
    drawer
    can-back
    :back-label="t('portal.backMarket')"
    @back="$emit('close')"
    :title="t('portal.sell')"
    @close="$emit('close')"
  >
    <div class="tabs">
      <button :aria-pressed="!listed" @click="listed = false">
        {{ t('portal.sealed') }} · {{ sealed.length }}</button
      ><button :aria-pressed="listed" @click="listed = true">
        {{ t('portal.listed') }} · {{ activeListings.length }}
      </button>
    </div>
    <form v-if="rows.length" @submit.prevent="apply()">
      <div class="segments pricing-presets">
        <button type="button" :aria-pressed="mode === 'quick'" @click="mode = 'quick'">
          {{ isZh ? '抢卖一 -$0.01' : 'Undercut -1¢' }}
        </button>
        <button type="button" :aria-pressed="mode === 'floor'" @click="mode = 'floor'">
          {{ isZh ? '跟地板价' : 'Match Floor' }}
        </button>
        <button type="button" :aria-pressed="mode === 'relative'" @click="mode = 'relative'">
          {{ t('portal.adjust') }}
        </button>
        <button type="button" :aria-pressed="mode === 'fixed'" @click="mode = 'fixed'">
          {{ t('portal.fixed') }}
        </button>
      </div>

      <p v-if="mode === 'quick' || mode === 'floor'" class="preset-hint">
        {{
          mode === 'quick'
            ? isZh
              ? '按各卡种当前市场地板价自动减 $0.01 抢占卖一，跨卡种批量上架无需手动改价。'
              : 'Auto-prices each card 1¢ below its SKU floor for top-of-book placement.'
            : isZh
              ? '按各卡种当前市场地板价一键对齐定价。'
              : 'Matches each card to its own SKU current floor price.'
        }}
      </p>
      <label v-else-if="mode === 'relative'"
        >{{ t('portal.adjust')
        }}<input v-model.number="percent" type="number" required min="-99" step="0.1"
      /></label>
      <label v-else
        >{{ t('portal.fixed') }} ($)<input
          v-model.number="price"
          type="number"
          required
          min="0.01"
          max="100000"
          step="0.01"
      /></label>

      <button
        type="button"
        class="link"
        @click="ids = ids.length === rows.length ? [] : rows.map((c) => c.id)"
      >
        {{ t('portal.select') }} · {{ ids.length }} / {{ rows.length }}
      </button>
      <div class="card-options">
        <div v-for="card in rows" :key="card.id" class="line flex-wrap py-1">
          <label
            ><input v-model="ids" type="checkbox" :value="card.id" /><span
              >{{ series[card.sku].name }} #{{ card.id
              }}<small
                >{{ listed ? money(card.price) + ' → ' : '' }}{{ money(quote(card.sku)) }}
                <em class="floor-ref"
                  >({{ isZh ? '地板' : 'Floor' }} {{ money(skuFloor(card.sku)) }})</em
                ></small
              ></span
            ></label
          >
          <button v-if="listed && preview" type="button" class="link" @click="sell(card.id)">
            {{ t('portal.simSale') }}
          </button>
        </div>
      </div>

      <div v-if="confirmLowPrice" class="low-price-warn" role="alert">
        {{
          isZh
            ? '检测到所选挂单定价低于市场地板价 70%，为防误操作请再次点击下方按钮确认提交。'
            : 'Selected price is below 70% of floor price. Click confirm again to proceed.'
        }}
      </div>

      <button class="primary" :disabled="busy || !ids.length">
        {{
          confirmLowPrice
            ? isZh
              ? '确认低价提交'
              : 'Confirm Low Price'
            : t(listed ? 'portal.reprice' : 'portal.list')
        }}
      </button>
      <div v-if="listed" class="delist-actions">
        <button
          type="button"
          class="secondary"
          :disabled="busy || !ids.length"
          @click="apply(true)"
        >
          {{ t('portal.remove') }}
        </button>
        <button
          type="button"
          class="danger-outline"
          :disabled="busy || !activeListings.length"
          @click="delistAll"
        >
          {{ isZh ? '一键全部下架' : 'Delist All' }} ({{ activeListings.length }})
        </button>
      </div>
    </form>
    <p v-else>{{ t('portal.noCards') }}</p>
    <p v-if="customNotice" role="status">{{ customNotice }}</p>
    <p v-else-if="info" role="status">{{ t('portal.' + info) }}</p>
  </Sheet>
</template>
<style scoped>
.pricing-presets {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
}
.preset-hint {
  margin: 0;
  font-size: 12px;
  color: var(--ink-muted, #9aa4b2);
  line-height: 1.45;
}
.floor-ref {
  font-style: normal;
  opacity: 0.72;
  margin-left: 4px;
}
.low-price-warn {
  padding: 10px 12px;
  border-radius: 10px;
  background: rgba(245, 158, 11, 0.14);
  border: 1px solid rgba(245, 158, 11, 0.42);
  color: #fbbf24;
  font-size: 12.5px;
  line-height: 1.45;
}
.delist-actions {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}
.danger-outline {
  border-radius: 12px;
  padding: 10px 12px;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  background: rgba(239, 68, 68, 0.1);
  border: 1px solid rgba(239, 68, 68, 0.45);
  color: #f87171;
  transition: background 0.15s ease;
}
.danger-outline:hover:not(:disabled) {
  background: rgba(239, 68, 68, 0.2);
}
.danger-outline:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
</style>
