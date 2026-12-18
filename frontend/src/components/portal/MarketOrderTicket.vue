<script setup lang="ts">
import { computed, inject, ref, watch } from 'vue'
import { marketKey } from '@/composables/usePortalMarket'
import * as api from '@/api/portalEcosystem'
import { cents, money } from '@/mock/store'
import { deriveCardPattern } from '@/components/rewards/cardPatterns'

export interface SelectedAskOffer {
  id: number
  cardId: number
  cardCode?: string
  price: number
  seller: string
  own?: boolean
}

const props = defineProps<{
  side: 'buy' | 'sell'
  buyMode: 'instant' | 'bid'
  selectedOffer: SelectedAskOffer | null
  floorCents: number
  bestBidCents: number
  avg24hCents: number
  presetPriceCents?: number | null
}>()

const emit = defineEmits<{
  (e: 'update:side', v: 'buy' | 'sell'): void
  (e: 'update:buyMode', v: 'instant' | 'bid'): void
  (e: 'clear-offer'): void
  (e: 'open-manage'): void
}>()

const market = inject(marketKey)!
const { preview, series, sku, code, balance, asks, sealed, listed, busy } = market

const currentSeries = computed(() => series.value[sku.value])

// Buy state
const instantQty = ref(1)
const bidQty = ref(1)
const bidPriceDollar = ref('0.20')

// Sell state (this SKU's sealed cards)
const sellPriceMode = ref<'undercut' | 'floor' | 'avg' | 'custom'>('undercut')
const sellCustomDollar = ref('0.20')
const selectedSellCardIds = ref<number[]>([])
const confirmLowSell = ref(false)
const feedback = ref<{ kind: 'ok' | 'err'; text: string } | null>(null)

const availableAsks = computed(() => asks.value.filter((a) => !a.own))
const mySealedForSku = computed(() => sealed.value.filter((c) => c.sku === sku.value))
const myListedForSku = computed(() => listed.value.filter((c) => c.sku === sku.value))

const activeRefFloor = computed(() => props.floorCents || availableAsks.value[0]?.price || 0)

watch(
  () => [props.floorCents, props.bestBidCents, props.avg24hCents, sku.value] as const,
  ([fl, bb, avg]) => {
    const defaultBid = bb > 0 ? bb : fl > 1 ? fl - 1 : avg || 20
    bidPriceDollar.value = (Math.max(1, defaultBid) / 100).toFixed(2)
    const defaultSell = fl > 1 ? fl - 1 : avg || 20
    sellCustomDollar.value = (Math.max(1, defaultSell) / 100).toFixed(2)
    selectedSellCardIds.value = mySealedForSku.value.slice(0, 1).map((c) => c.id)
    confirmLowSell.value = false
    feedback.value = null
  },
  { immediate: true },
)

watch(
  () => props.presetPriceCents,
  (val) => {
    if (val && val > 0) {
      const formatted = (val / 100).toFixed(2)
      if (props.side === 'buy') {
        bidPriceDollar.value = formatted
      } else {
        sellPriceMode.value = 'custom'
        sellCustomDollar.value = formatted
      }
    }
  },
)

watch(
  () => mySealedForSku.value.map((c) => c.id).join(','),
  () => {
    const valid = new Set(mySealedForSku.value.map((c) => c.id))
    selectedSellCardIds.value = selectedSellCardIds.value.filter((id) => valid.has(id))
    if (!selectedSellCardIds.value.length && mySealedForSku.value.length) {
      selectedSellCardIds.value = [mySealedForSku.value[0].id]
    }
  },
)

watch([sellPriceMode, sellCustomDollar, selectedSellCardIds], () => {
  confirmLowSell.value = false
})

// ==================== Computed Pricing ====================

const instantTotalCents = computed(() => {
  if (props.selectedOffer && !props.selectedOffer.own) {
    return props.selectedOffer.price
  }
  const q = Math.max(1, Math.min(instantQty.value, availableAsks.value.length || 1))
  return availableAsks.value.slice(0, q).reduce((acc, item) => acc + item.price, 0)
})

const instantFillableQty = computed(() => {
  if (props.selectedOffer && !props.selectedOffer.own) return 1
  return Math.min(instantQty.value, availableAsks.value.length)
})

const bidUnitCents = computed(() => {
  const n = Number(bidPriceDollar.value)
  if (!Number.isFinite(n) || n <= 0) return 0
  return cents(n)
})

const bidTotalCents = computed(() => bidUnitCents.value * Math.max(1, bidQty.value))

const sellUnitCents = computed(() => {
  const fl = activeRefFloor.value
  if (sellPriceMode.value === 'undercut') return fl > 1 ? fl - 1 : Math.max(1, fl)
  if (sellPriceMode.value === 'floor') return Math.max(1, fl)
  if (sellPriceMode.value === 'avg') return Math.max(1, props.avg24hCents || fl)
  const n = Number(sellCustomDollar.value)
  if (!Number.isFinite(n) || n <= 0) return 0
  return cents(n)
})

const sellTotalCents = computed(() => sellUnitCents.value * selectedSellCardIds.value.length)

const sellLowPriceRisk = computed(
  () => activeRefFloor.value > 0 && sellUnitCents.value > 0 && sellUnitCents.value < Math.round(activeRefFloor.value * 0.7),
)

const sellDiffText = computed(() => {
  if (!activeRefFloor.value || !sellUnitCents.value) return ''
  const diff = sellUnitCents.value - activeRefFloor.value
  if (diff === 0) return '与当前地板价持平'
  if (diff < 0) return `低于地板价 ${money(-diff)}（预计更快成交）`
  return `高于地板价 +${money(diff)}`
})

function stepDollar(target: 'bid' | 'sell', deltaCents: number) {
  if (target === 'bid') {
    const next = Math.max(1, bidUnitCents.value + deltaCents)
    bidPriceDollar.value = (next / 100).toFixed(2)
  } else {
    sellPriceMode.value = 'custom'
    const next = Math.max(1, sellUnitCents.value + deltaCents)
    sellCustomDollar.value = (next / 100).toFixed(2)
  }
}

function setBidChip(priceCents: number) {
  if (priceCents <= 0) return
  bidPriceDollar.value = (priceCents / 100).toFixed(2)
}

function toggleSellCard(id: number) {
  if (selectedSellCardIds.value.includes(id)) {
    selectedSellCardIds.value = selectedSellCardIds.value.filter((i) => i !== id)
  } else {
    selectedSellCardIds.value = [...selectedSellCardIds.value, id]
  }
}

function toggleSelectAllSell() {
  if (selectedSellCardIds.value.length === mySealedForSku.value.length) {
    selectedSellCardIds.value = []
  } else {
    selectedSellCardIds.value = mySealedForSku.value.map((c) => c.id)
  }
}

function cardSwatch(id: number): string {
  const pat = deriveCardPattern({
    id,
    cardCode: `#${id}`,
    skuCode: code.value,
    theme: currentSeries.value?.theme,
  })
  return pat.material.swatch
}

// ==================== Actions ====================

async function submitInstantBuy() {
  feedback.value = null
  if (props.selectedOffer && !props.selectedOffer.own) {
    const ok = await market.buy(1, { id: props.selectedOffer.id, price: props.selectedOffer.price })
    if (ok) {
      feedback.value = { kind: 'ok', text: `已购入指定卡片（${money(props.selectedOffer.price)}），已存入卡包。` }
      emit('clear-offer')
    }
    return
  }
  const qty = Math.max(1, Math.min(instantQty.value, availableAsks.value.length))
  if (qty <= 0) {
    feedback.value = { kind: 'err', text: '当前暂无可购买的非本人挂单。' }
    return
  }
  const ok = await market.buy(qty)
  if (ok) {
    feedback.value = { kind: 'ok', text: `已直购 ${qty} 张，卡片已自动转入卡包。` }
    instantQty.value = 1
  }
}

async function submitBidOrder() {
  feedback.value = null
  if (bidUnitCents.value < 1 || bidQty.value < 1) {
    feedback.value = { kind: 'err', text: '请填写有效的求购单价与数量。' }
    return
  }
  if (bidTotalCents.value > balance.value) {
    feedback.value = { kind: 'err', text: '可用余额不足以冻结该笔求购资金。' }
    return
  }
  const ok = await market.submitLimit('buy', bidUnitCents.value, bidQty.value)
  if (ok) {
    feedback.value = {
      kind: 'ok',
      text: `求购单已发布（${bidQty.value} 张 × ${money(bidUnitCents.value)}），已冻结 ${money(bidTotalCents.value)}。`,
    }
    bidQty.value = 1
  }
}

async function submitSellListings() {
  feedback.value = null
  const ids = selectedSellCardIds.value.slice()
  if (!ids.length) {
    feedback.value = { kind: 'err', text: '请先勾选至少 1 张封存卡。' }
    return
  }
  const unit = sellUnitCents.value
  if (!Number.isSafeInteger(unit) || unit < 1) {
    feedback.value = { kind: 'err', text: '请输入有效的挂单单价（至少 $0.01）。' }
    return
  }
  if (sellLowPriceRisk.value && !confirmLowSell.value) {
    confirmLowSell.value = true
    return
  }

  if (preview) {
    const ok = preview.manage(ids, 'list', ids.map(() => unit))
    if (!ok) {
      feedback.value = { kind: 'err', text: '上架失败，请检查卡片状态与价格。' }
      return
    }
    confirmLowSell.value = false
    feedback.value = { kind: 'ok', text: `已挂单 ${ids.length} 张（单价 ${money(unit)}）。` }
    return
  }

  const ok = await market.mutate(
    () =>
      api.batchListCards({
        items: ids.map((card_id) => ({
          card_id,
          sku_code: code.value,
          price_cents: unit,
        })),
        confirm_low_price: confirmLowSell.value,
      }),
    '已提交挂单',
  )
  if (ok) {
    confirmLowSell.value = false
    feedback.value = { kind: 'ok', text: `已挂单 ${ids.length} 张（单价 ${money(unit)}）。` }
  }
}
</script>

<template>
  <aside class="order-ticket" aria-label="单品交易面板">
    <!-- Top Buy / Sell Toggle -->
    <div class="ot-side-tabs" role="tablist">
      <button
        type="button"
        role="tab"
        :aria-selected="side === 'buy'"
        class="ot-side-btn"
        :class="{ 'is-buy-active': side === 'buy' }"
        @click="emit('update:side', 'buy')"
      >
        买入
      </button>
      <button
        type="button"
        role="tab"
        :aria-selected="side === 'sell'"
        class="ot-side-btn"
        :class="{ 'is-sell-active': side === 'sell' }"
        @click="emit('update:side', 'sell')"
      >
        卖出（{{ mySealedForSku.length }}）
      </button>
    </div>

    <!-- Reference Strip -->
    <div class="ot-ref-bar">
      <div>
        <span>地板/卖一</span>
        <strong class="mono">{{ activeRefFloor ? money(activeRefFloor) : '—' }}</strong>
      </div>
      <div>
        <span>最高求购</span>
        <strong class="mono">{{ bestBidCents ? money(bestBidCents) : '—' }}</strong>
      </div>
      <div>
        <span>24h 均价</span>
        <strong class="mono">{{ avg24hCents ? money(avg24hCents) : '—' }}</strong>
      </div>
    </div>

    <!-- ==================== BUY MODE ==================== -->
    <div v-if="side === 'buy'" class="ot-body">
      <div class="ot-sub-seg">
        <button
          type="button"
          :class="{ active: buyMode === 'instant' }"
          @click="emit('update:buyMode', 'instant')"
        >
          直接买（{{ availableAsks.length }}）
        </button>
        <button
          type="button"
          :class="{ active: buyMode === 'bid' }"
          @click="emit('update:buyMode', 'bid')"
        >
          发布求购
        </button>
      </div>

      <!-- Instant Buy -->
      <template v-if="buyMode === 'instant'">
        <div v-if="selectedOffer && !selectedOffer.own" class="ot-selected-card">
          <div>
            <small>已选中指定在售卡</small>
            <strong class="mono">{{ selectedOffer.cardCode || `#${selectedOffer.cardId}` }}</strong>
            <span>卖家 {{ selectedOffer.seller }} · {{ money(selectedOffer.price) }}</span>
          </div>
          <button type="button" class="ot-clear-btn" @click="emit('clear-offer')">改按最低价扫货</button>
        </div>

        <div v-else class="ot-field">
          <div class="ot-field-head">
            <label>购买数量</label>
            <span class="ot-hint">当前可成交 {{ availableAsks.length }} 张</span>
          </div>
          <div class="ot-stepper">
            <button type="button" :disabled="instantQty <= 1" @click="instantQty = Math.max(1, instantQty - 1)">−</button>
            <input v-model.number="instantQty" type="number" min="1" :max="Math.max(1, availableAsks.length)" />
            <button
              type="button"
              :disabled="instantQty >= availableAsks.length"
              @click="instantQty = Math.min(Math.max(1, availableAsks.length), instantQty + 1)"
            >
              +
            </button>
          </div>
        </div>

        <div class="ot-summary">
          <div>
            <span>可用余额</span>
            <strong class="mono">{{ money(balance) }}</strong>
          </div>
          <div>
            <span>预计成交</span>
            <strong class="mono">{{ instantFillableQty }} 张</strong>
          </div>
          <div class="is-total">
            <span>本次实付</span>
            <strong class="mono">{{ money(instantTotalCents) }}</strong>
          </div>
        </div>

        <button
          type="button"
          class="ot-submit is-buy"
          :disabled="busy || instantFillableQty < 1 || instantTotalCents > balance"
          @click="submitInstantBuy"
        >
          {{
            instantFillableQty < 1
              ? '暂无可买挂单'
              : instantTotalCents > balance
                ? '可用余额不足'
                : `直购 ${instantFillableQty} 张 · ${money(instantTotalCents)}`
          }}
        </button>
      </template>

      <!-- Place Bid Order -->
      <template v-else>
        <div class="ot-field">
          <div class="ot-field-head">
            <label>求购单价（$）</label>
            <span class="ot-hint">卖家低价上架将自动撮合</span>
          </div>
          <div class="ot-price-input">
            <button type="button" @click="stepDollar('bid', -1)">-0.01</button>
            <input v-model="bidPriceDollar" type="number" min="0.01" step="0.01" />
            <button type="button" @click="stepDollar('bid', 1)">+0.01</button>
          </div>
          <div class="ot-chips">
            <button v-if="bestBidCents" type="button" @click="setBidChip(bestBidCents + 1)">
              买一 +1¢ ({{ money(bestBidCents + 1) }})
            </button>
            <button v-if="activeRefFloor" type="button" @click="setBidChip(Math.max(1, activeRefFloor - 1))">
              地板 -1¢ ({{ money(Math.max(1, activeRefFloor - 1)) }})
            </button>
            <button v-if="avg24hCents" type="button" @click="setBidChip(avg24hCents)">
              24h均价 ({{ money(avg24hCents) }})
            </button>
          </div>
        </div>

        <div class="ot-field">
          <div class="ot-field-head">
            <label>求购数量（张）</label>
          </div>
          <div class="ot-stepper">
            <button type="button" :disabled="bidQty <= 1" @click="bidQty = Math.max(1, bidQty - 1)">−</button>
            <input v-model.number="bidQty" type="number" min="1" max="50" />
            <button type="button" @click="bidQty = Math.min(50, bidQty + 1)">+</button>
          </div>
        </div>

        <div class="ot-summary">
          <div>
            <span>可用余额</span>
            <strong class="mono">{{ money(balance) }}</strong>
          </div>
          <div class="is-total">
            <span>需冻结资金</span>
            <strong class="mono">{{ money(bidTotalCents) }}</strong>
          </div>
        </div>

        <button
          type="button"
          class="ot-submit is-buy"
          :disabled="busy || bidUnitCents < 1 || bidTotalCents > balance"
          @click="submitBidOrder"
        >
          {{ bidTotalCents > balance ? '可用余额不足' : `发布求购 · 冻结 ${money(bidTotalCents)}` }}
        </button>
      </template>
    </div>

    <!-- ==================== SELL MODE ==================== -->
    <div v-else class="ot-body">
      <div class="ot-field">
        <div class="ot-field-head">
          <label>选择本类目可售封存卡</label>
          <button
            v-if="mySealedForSku.length"
            type="button"
            class="ot-link-btn"
            @click="toggleSelectAllSell"
          >
            {{ selectedSellCardIds.length === mySealedForSku.length ? '取消全选' : `全选 (${mySealedForSku.length})` }}
          </button>
        </div>

        <div v-if="!mySealedForSku.length" class="ot-empty-sell">
          <p>当前类目暂无未启用封存卡可挂单。</p>
          <small v-if="myListedForSku.length">你在此类目已有 {{ myListedForSku.length }} 张在售挂单。</small>
        </div>

        <div v-else class="ot-card-checklist">
          <label
            v-for="card in mySealedForSku"
            :key="card.id"
            class="ot-card-row"
            :class="{ checked: selectedSellCardIds.includes(card.id) }"
          >
            <input
              type="checkbox"
              :checked="selectedSellCardIds.includes(card.id)"
              @change="toggleSellCard(card.id)"
            />
            <i class="swatch-dot" :style="{ background: cardSwatch(card.id) }" />
            <span class="ot-card-name">{{ currentSeries?.name }}</span>
            <code class="mono">#{{ card.id }}</code>
          </label>
        </div>
      </div>

      <div class="ot-field">
        <div class="ot-field-head">
          <label>定价策略</label>
          <span class="ot-hint">{{ sellDiffText }}</span>
        </div>
        <div class="ot-chips">
          <button
            type="button"
            :class="{ active: sellPriceMode === 'undercut' }"
            @click="sellPriceMode = 'undercut'"
          >
            优先卖 -1¢
          </button>
          <button
            type="button"
            :class="{ active: sellPriceMode === 'floor' }"
            @click="sellPriceMode = 'floor'"
          >
            跟地板价
          </button>
          <button
            type="button"
            :class="{ active: sellPriceMode === 'avg' }"
            @click="sellPriceMode = 'avg'"
          >
            24h均价
          </button>
          <button
            type="button"
            :class="{ active: sellPriceMode === 'custom' }"
            @click="sellPriceMode = 'custom'"
          >
            自定义
          </button>
        </div>

        <div v-if="sellPriceMode === 'custom'" class="ot-price-input">
          <button type="button" @click="stepDollar('sell', -1)">-0.01</button>
          <input v-model="sellCustomDollar" type="number" min="0.01" step="0.01" />
          <button type="button" @click="stepDollar('sell', 1)">+0.01</button>
        </div>
      </div>

      <div v-if="confirmLowSell" class="ot-warn" role="alert">
        所设单价 {{ money(sellUnitCents) }} 低于当前地板价 70%（{{ money(activeRefFloor) }}），请再次点击确认提交，避免误挂低价。
      </div>

      <div class="ot-summary">
        <div>
          <span>已选卡片 / 单价</span>
          <strong class="mono">{{ selectedSellCardIds.length }} 张 × {{ money(sellUnitCents) }}</strong>
        </div>
        <div class="is-total">
          <span>预计总到账</span>
          <strong class="mono">{{ money(sellTotalCents) }}</strong>
        </div>
      </div>

      <button
        type="button"
        class="ot-submit is-sell"
        :disabled="busy || !selectedSellCardIds.length || sellUnitCents < 1"
        @click="submitSellListings"
      >
        {{
          confirmLowSell
            ? `确认低价挂单（${selectedSellCardIds.length} 张 · ${money(sellTotalCents)}）`
            : `挂单出售 ${selectedSellCardIds.length} 张 · ${money(sellTotalCents)}`
        }}
      </button>

      <button type="button" class="ot-manage-link" @click="emit('open-manage')">
        跨卡种批量管理 / 批量改价 / 下架（在售 {{ listed.length }}）→
      </button>
    </div>

    <p v-if="feedback" class="ot-feedback" :class="feedback.kind" role="status">
      {{ feedback.text }}
    </p>
  </aside>
</template>

<style scoped>
.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-variant-numeric: tabular-nums;
}

.order-ticket {
  border-radius: 14px;
  border: 1px solid rgba(255, 255, 255, 0.09);
  background: #12161f;
  padding: 16px;
  color: #e5e7eb;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.ot-side-tabs {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
  padding: 4px;
  border-radius: 10px;
  background: #0b0e14;
  border: 1px solid rgba(255, 255, 255, 0.06);
}

.ot-side-btn {
  height: 36px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: #9ca3af;
  font-size: 13.5px;
  font-weight: 700;
  cursor: pointer;
  transition: background 0.15s ease, color 0.15s ease;
}

.ot-side-btn.is-buy-active {
  background: #2563eb;
  color: #ffffff;
}

.ot-side-btn.is-sell-active {
  background: #d97706;
  color: #111827;
}

.ot-ref-bar {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
  padding: 9px 10px;
  border-radius: 9px;
  background: #0d1017;
  border: 1px solid rgba(255, 255, 255, 0.06);
}

.ot-ref-bar > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.ot-ref-bar span {
  font-size: 11px;
  color: #6b7280;
}

.ot-ref-bar strong {
  font-size: 12.5px;
  color: #f3f4f6;
}

.ot-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.ot-sub-seg {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}

.ot-sub-seg button {
  height: 32px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.08);
  background: #171c27;
  color: #9ca3af;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
}

.ot-sub-seg button.active {
  border-color: rgba(59, 130, 246, 0.6);
  background: rgba(37, 99, 235, 0.18);
  color: #eff6ff;
}

.ot-selected-card {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  padding: 10px 12px;
  border-radius: 9px;
  background: rgba(37, 99, 235, 0.12);
  border: 1px solid rgba(59, 130, 246, 0.42);
}

.ot-selected-card > div {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.ot-selected-card small {
  font-size: 10.5px;
  color: #93c5fd;
}

.ot-selected-card strong {
  font-size: 13px;
  color: #f9fafb;
}

.ot-selected-card span {
  font-size: 11.5px;
  color: #cbd5e1;
}

.ot-clear-btn {
  flex: none;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(15, 23, 42, 0.6);
  color: #e5e7eb;
  border-radius: 7px;
  padding: 4px 8px;
  font-size: 11px;
  cursor: pointer;
}

.ot-field {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.ot-field-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  font-size: 12px;
}

.ot-field-head label {
  color: #d1d5db;
  font-weight: 600;
}

.ot-hint {
  font-size: 11px;
  color: #9ca3af;
}

.ot-link-btn {
  border: 0;
  background: transparent;
  color: #60a5fa;
  font-size: 11.5px;
  cursor: pointer;
  padding: 0;
}

.ot-stepper,
.ot-price-input {
  display: grid;
  grid-template-columns: 54px 1fr 54px;
  gap: 6px;
}

.ot-stepper button,
.ot-price-input button {
  height: 38px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.1);
  background: #181d29;
  color: #e5e7eb;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
}

.ot-stepper button:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.ot-stepper input,
.ot-price-input input {
  height: 38px;
  width: 100%;
  min-width: 0;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.12);
  background: #0b0e14;
  color: #f9fafb;
  text-align: center;
  font-size: 14px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.ot-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.ot-chips button {
  height: 28px;
  padding: 0 9px;
  border-radius: 7px;
  border: 1px solid rgba(255, 255, 255, 0.1);
  background: #171c27;
  color: #cbd5e1;
  font-size: 11.5px;
  cursor: pointer;
}

.ot-chips button.active,
.ot-chips button:hover {
  border-color: rgba(245, 158, 11, 0.55);
  background: rgba(245, 158, 11, 0.14);
  color: #fef3c7;
}

.ot-empty-sell {
  padding: 12px;
  border-radius: 9px;
  background: #0d1017;
  border: 1px dashed rgba(255, 255, 255, 0.1);
  font-size: 12px;
  color: #9ca3af;
}

.ot-empty-sell p {
  margin: 0 0 3px;
}

.ot-card-checklist {
  max-height: 156px;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.ot-card-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 7px 9px;
  border-radius: 8px;
  background: #0d1017;
  border: 1px solid rgba(255, 255, 255, 0.06);
  font-size: 12px;
  cursor: pointer;
}

.ot-card-row.checked {
  border-color: rgba(245, 158, 11, 0.48);
  background: rgba(245, 158, 11, 0.08);
}

.ot-card-name {
  flex: 1 1 auto;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: #e5e7eb;
}

.swatch-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
  border: 1px solid rgba(255, 255, 255, 0.35);
}

.ot-summary {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border-radius: 9px;
  background: #0d1017;
  border: 1px solid rgba(255, 255, 255, 0.06);
  font-size: 12px;
}

.ot-summary > div {
  display: flex;
  justify-content: space-between;
  align-items: center;
  color: #9ca3af;
}

.ot-summary > div strong {
  color: #e5e7eb;
}

.ot-summary > div.is-total {
  padding-top: 6px;
  border-top: 1px solid rgba(255, 255, 255, 0.07);
  font-size: 13px;
  color: #f3f4f6;
}

.ot-summary > div.is-total strong {
  font-size: 15px;
  color: #fbbf24;
}

.ot-warn {
  padding: 9px 11px;
  border-radius: 8px;
  background: rgba(245, 158, 11, 0.12);
  border: 1px solid rgba(245, 158, 11, 0.42);
  color: #fde68a;
  font-size: 12px;
  line-height: 1.45;
}

.ot-submit {
  height: 44px;
  border-radius: 10px;
  border: 0;
  font-size: 13.5px;
  font-weight: 700;
  cursor: pointer;
}

.ot-submit.is-buy {
  background: #2563eb;
  color: #ffffff;
}

.ot-submit.is-sell {
  background: #eab308;
  color: #111827;
}

.ot-submit:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.ot-manage-link {
  border: 1px solid rgba(255, 255, 255, 0.1);
  background: transparent;
  color: #9ca3af;
  border-radius: 8px;
  height: 34px;
  font-size: 12px;
  cursor: pointer;
}

.ot-manage-link:hover {
  color: #f3f4f6;
  border-color: rgba(255, 255, 255, 0.22);
}

.ot-feedback {
  margin: 0;
  padding: 8px 10px;
  border-radius: 8px;
  font-size: 12px;
}

.ot-feedback.ok {
  background: rgba(16, 185, 129, 0.12);
  border: 1px solid rgba(16, 185, 129, 0.35);
  color: #6ee7b7;
}

.ot-feedback.err {
  background: rgba(239, 68, 68, 0.12);
  border: 1px solid rgba(239, 68, 68, 0.35);
  color: #fca5a5;
}
</style>
