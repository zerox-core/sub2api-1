<script setup lang="ts">
import { computed, provide, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { money, cents, number, stamp, sum, day } from '@/mock/store'
import { useAppStore } from '@/stores'
import { marketKey, usePortalMarket, buildMarketHoloCard } from '@/composables/usePortalMarket'
import PortalShell from '@/components/portal/PortalShell.vue'
import CandleChart from '@/components/portal/CandleChart.vue'
import ManageListings from '@/components/portal/ManageListings.vue'
import MarketBroadcastBar from '@/components/portal/MarketBroadcastBar.vue'
import CardProvenanceModal from '@/components/portal/CardProvenanceModal.vue'
import MarketOrderTicket, { type SelectedAskOffer } from '@/components/portal/MarketOrderTicket.vue'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import {
  MATERIAL_PACKS,
  classifyCardId,
  deriveCardPattern,
  type CardIdKind,
} from '@/components/rewards/cardPatterns'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const market = usePortalMarket()
provide(marketKey, market)
const { preview, series, sku, code, asks, bids: bidList, sealed, balance, resetCard,
  tape: fullTape, bars, period, pricing, skuAlerts, skuOrders, loading, busy } = market
const app = useAppStore()
const route = useRoute()
const router = useRouter()
const currentSeries = computed(() => series.value[sku.value])
const provenanceOpen = ref(false)
const provenanceCode = ref('')

// Unified Right-hand OrderTicket state
const ticketSide = ref<'buy' | 'sell'>(route.query.side === 'sell' ? 'sell' : 'buy')
const ticketBuyMode = ref<'instant' | 'bid'>('instant')
const selectedOffer = ref<SelectedAskOffer | null>(null)
const ticketPresetPrice = ref<number | null>(null)

watch(
  () => route.query.side,
  (s) => {
    if (s === 'sell') ticketSide.value = 'sell'
    else if (s === 'buy') ticketSide.value = 'buy'
  },
)

watch(sku, () => {
  selectedOffer.value = null
})

function selectAskRow(a: { id: number; cardId: number; cardCode?: string; price: number; seller: string; own?: boolean }) {
  if (a.own) return
  selectedOffer.value = {
    id: a.id,
    cardId: a.cardId,
    cardCode: a.cardCode,
    price: a.price,
    seller: a.seller,
    own: a.own,
  }
  ticketSide.value = 'buy'
  ticketBuyMode.value = 'instant'
}

function openSellInTicket() {
  ticketSide.value = 'sell'
}

function openBidInTicket() {
  ticketSide.value = 'buy'
  ticketBuyMode.value = 'bid'
}

function openProvenance(codeOrId: string) {
  provenanceCode.value = codeOrId
  provenanceOpen.value = true
}

type PanelTab = 'listings' | 'bids' | 'trades' | 'chart'
const activeTab = ref<PanelTab>('listings')

// Listing Filter / Sort (BUFF-style toolbar)
const filterText = ref('')
const filterMaterial = ref('')
const filterIdKind = ref<'' | CardIdKind>('')
const minPriceInput = ref('')
const maxPriceInput = ref('')
const sortBy = ref<'price_asc' | 'price_desc' | 'newest' | 'seed_asc'>('price_asc')

const decoratedAsks = computed(() =>
  asks.value.map((a) => {
    const pattern = deriveCardPattern({
      cardCode: a.cardCode || `#${a.id}`,
      id: a.cardId,
      skuCode: currentSeries.value?.code ?? '',
      theme: a.theme || currentSeries.value?.theme,
    })
    const idMeta = classifyCardId(a.cardCode || '')
    return {
      ...a,
      pattern,
      idMeta,
    }
  }),
)

const filteredAsks = computed(() => {
  const q = filterText.value.trim().toLowerCase()
  const minCents = minPriceInput.value !== '' && Number.isFinite(Number(minPriceInput.value))
    ? Math.max(0, cents(Number(minPriceInput.value)))
    : null
  const maxCents = maxPriceInput.value !== '' && Number.isFinite(Number(maxPriceInput.value))
    ? Math.max(0, cents(Number(maxPriceInput.value)))
    : null

  return decoratedAsks.value
    .filter((a) => {
      if (filterMaterial.value && a.pattern.material.id !== filterMaterial.value) return false
      if (filterIdKind.value && a.idMeta.kind !== filterIdKind.value) return false
      if (q) {
        const hay = `${a.seller} ${a.cardCode} ${a.title} ${a.displayLabel} ${a.pattern.material.name} ${a.pattern.seedLabel} ${a.idMeta.kindLabel} #${a.id}`.toLowerCase()
        if (!hay.includes(q)) return false
      }
      if (minCents != null && a.price < minCents) return false
      if (maxCents != null && a.price > maxCents) return false
      return true
    })
    .slice()
    .sort((a, b) => {
      if (sortBy.value === 'price_desc') return b.price - a.price
      if (sortBy.value === 'newest') return Date.parse(b.createdAt || '') - Date.parse(a.createdAt || '')
      if (sortBy.value === 'seed_asc') return a.pattern.seed - b.pattern.seed
      return a.price - b.price
    })
})

function resetFilters() {
  filterText.value = ''
  filterMaterial.value = ''
  filterIdKind.value = ''
  minPriceInput.value = ''
  maxPriceInput.value = ''
  sortBy.value = 'price_asc'
}

// Color convention toggle: false = 绿涨红跌 (default), true = 红涨绿跌 (A股盘面)
const cnColor = ref(localStorage.getItem('sub2api.kline.cnColor') === '1')
function toggleColorMode() {
  cnColor.value = !cnColor.value
  localStorage.setItem('sub2api.kline.cnColor', cnColor.value ? '1' : '0')
}

const upColor = computed(() => (cnColor.value ? '#ef4444' : '#10b981'))
const downColor = computed(() => (cnColor.value ? '#10b981' : '#ef4444'))

const dayTape = computed(() => fullTape.value.filter(tick => tick.time >= (preview?.now ?? Date.now()) - day))

const floor = computed(
  () =>
    asks.value[0]?.price ??
    dayTape.value[dayTape.value.length - 1]?.price ??
    currentSeries.value?.floor ?? 0,
)
const bestBid = computed(() => bidList.value[0]?.price ?? (preview ? Math.max(50, floor.value - 15) : 0))
const spread = computed(() => Math.max(0, floor.value - bestBid.value))

const quoteStats = computed(() => {
  const pricingData = pricing.value
  if (pricingData) {
    const pct = pricingData.change_24h_pct
    const last = fullTape.value.at(-1)?.price ?? floor.value
    return {
      high: pricingData.high_24h_cents, low: pricingData.low_24h_cents,
      vol: pricingData.volume_24h, avg: pricingData.vwap_24h_cents, pct,
      diff: pct > -100 ? last - Math.round(last / (1 + pct / 100)) : 0,
    }
  }
  const list = dayTape.value
  const first = list[0]?.price ?? floor.value
  const last = list[list.length - 1]?.price ?? floor.value
  const high = Math.max(...list.map((r) => r.price), floor.value)
  const low = Math.min(...list.map((r) => r.price), floor.value)
  const vol = sum(list, (r) => r.qty)
  const avg = vol ? Math.round(sum(list, (r) => r.price * r.qty) / vol) : floor.value
  const diff = last - first
  const pct = first ? (diff / first) * 100 : 0
  return { first, last, high, low, vol, avg, diff, pct }
})

const heroHoloCard = computed(() => {
  if (!currentSeries.value) return null
  const topAsk = asks.value[0]
  return buildMarketHoloCard({
    id: topAsk?.cardId ?? sku.value + 1,
    skuIndex: sku.value,
    code: currentSeries.value.code,
    title: topAsk?.title || currentSeries.value.name,
    displayLabel: topAsk?.displayLabel || currentSeries.value.displayLabel,
    theme: topAsk?.theme || currentSeries.value.theme,
    cardCode: topAsk?.cardCode || '',
    totalUnits: topAsk?.totalUnits || currentSeries.value.units,
    maxCoveredCost: topAsk?.maxCoveredCost,
    usedCoveredCost: topAsk?.usedCoveredCost,
    usedUnits: topAsk?.usedUnits ?? 0,
    expiresAt: topAsk?.expiresAt ?? null,
    createdAt: topAsk?.createdAt,
  })
})

function buildRowHoloCard(a: (typeof asks.value)[number]) {
  return buildMarketHoloCard({
    id: a.cardId,
    skuIndex: sku.value,
    code: currentSeries.value?.code ?? '',
    title: a.title || currentSeries.value?.name || '',
    displayLabel: a.displayLabel || currentSeries.value?.displayLabel || '',
    theme: a.theme || currentSeries.value?.theme,
    cardCode: a.cardCode,
    totalUnits: a.totalUnits || currentSeries.value?.units || 0,
    maxCoveredCost: a.maxCoveredCost,
    usedCoveredCost: a.usedCoveredCost,
    usedUnits: a.usedUnits,
    expiresAt: a.expiresAt,
    createdAt: a.createdAt,
  })
}

const heroPattern = computed(() => {
  if (!heroHoloCard.value) return null
  return deriveCardPattern({
    cardCode: heroHoloCard.value.card_code,
    id: heroHoloCard.value.id,
    skuCode: heroHoloCard.value.sku_code,
    theme: heroHoloCard.value.theme,
  })
})

// Dual Orderbook (Bid 1..6 + Ask 1..6) inside Chart Tab
const bidDepth = computed(() => {
  const levels = bidList.value.slice(0, 6)
  const maxQty = Math.max(1, ...levels.map((l) => l.qty))
  return levels.map((l, idx) => ({
    ...l,
    rank: idx + 1,
    barPct: Math.max(12, Math.round((l.qty / maxQty) * 100)),
  }))
})

const askDepth = computed(() => {
  const levels = asks.value.slice(0, 6)
  const maxQty = Math.max(1, ...levels.map((l) => l.qty))
  return levels.map((l, idx) => ({
    ...l,
    rank: idx + 1,
    barPct: Math.max(12, Math.round((l.qty / maxQty) * 100)),
  }))
})

const bidVolTotal = computed(() => sum(bidDepth.value, (b) => b.qty))
const askVolTotal = computed(() => sum(askDepth.value, (a) => a.qty))
const bidPowerPct = computed(() => {
  const tot = bidVolTotal.value + askVolTotal.value
  return tot ? Math.round((bidVolTotal.value / tot) * 100) : 50
})

const totalStock = computed(() => sum(asks.value, (a) => a.qty))
const sealedOfSku = computed(() => sealed.value.filter((c) => c.sku === sku.value))

// Recent trades
const recentTrades = computed(() => {
  const list = fullTape.value.slice(-30)
  const out: { time: number; price: number; qty: number; up: boolean }[] = []
  for (let i = list.length - 1; i >= (preview ? 1 : 0) && out.length < 30; i--) {
    out.push({
      time: list[i].time,
      price: list[i].price,
      qty: list[i].qty,
      up: i === 0 || list[i].price >= list[i - 1].price,
    })
  }
  return out
})

// Order Ticket State (Buy / Sell + Market / Limit)
const tradeSide = ref<'buy' | 'sell'>('buy')
const orderType = ref<'market' | 'limit'>('market')
const limitPriceDollar = ref((floor.value / 100).toFixed(2))
const qty = ref(1)
const ticketFlash = ref(false)
const managing = ref(false)

watch(floor, (value, old) => {
  if (!preview && !old && !Number(limitPriceDollar.value)) limitPriceDollar.value = (value / 100).toFixed(2)
})
watch(code, () => {
  qty.value = 1
  limitPriceDollar.value = (floor.value / 100).toFixed(2)
  resetFilters()
})

function flashTicket() {
  ticketFlash.value = true
  setTimeout(() => {
    ticketFlash.value = false
  }, 900)
}

function step(delta: number) {
  qty.value = Math.max(1, Math.trunc(Number(qty.value)) + delta)
}

const marketQuote = computed(() => market.quote(qty.value))
const limitPriceCents = computed(() => {
  const val = Number(limitPriceDollar.value)
  return Number.isFinite(val) && val > 0 ? cents(val) : 0
})
const limitTotal = computed(() => limitPriceCents.value * Math.max(1, Math.trunc(Number(qty.value) || 1)))

async function submitOrder() {
  if (tradeSide.value === 'buy' && orderType.value === 'market') {
    if (await market.buy(qty.value)) qty.value = 1
    return
  }
  const price = limitPriceCents.value
  if (!preview) {
    if (await market.submitLimit(tradeSide.value, price, qty.value)) qty.value = 1
    return
  }
  if (!price) {
    preview.notify('请输入有效的委托价格')
    return
  }
  const res = preview.placeLimitOrder(sku.value, tradeSide.value, price, qty.value)
  if (res.error === 'noFunds') {
    preview.notify('付费余额不足，无法挂出限价买单')
  } else if (res.error === 'outOfStock') {
    preview.notify(`封存金库中可用的 ${currentSeries.value.name} 不足 ${qty.value} 张`)
  } else if (res.error) {
    preview.notify('请输入有效的价格与数量')
  } else {
    preview.notify(
      `已提交${tradeSide.value === 'buy' ? '限价买单' : '限价卖单'}：${money(price)} × ${qty.value}`,
    )
    qty.value = 1
  }
}

function quickBuyAsk(offer: { id: number; price: number }) {
  void market.buy(1, offer)
}

// Inline real Buy Order (求购) form inside the 采购 tab
const bidPriceDollar = ref(((bestBid.value || floor.value || 10) / 100).toFixed(2))
const bidQty = ref(1)
const bidPriceCents = computed(() => {
  const val = Number(bidPriceDollar.value)
  return Number.isFinite(val) && val > 0 ? cents(val) : 0
})
const bidTotalCents = computed(() => bidPriceCents.value * Math.max(1, Math.trunc(Number(bidQty.value) || 1)))
const bidPresets = computed(() => [
  { label: '地板 −$0.01', price: Math.max(1, floor.value - 1) },
  { label: '24h 均价', price: Math.max(1, quoteStats.value.avg || floor.value) },
  { label: '抢买一 +$0.01', price: Math.max(1, (bestBid.value || floor.value || 10) + 1) },
  { label: '卖一速买', price: Math.max(1, floor.value) },
])

watch(code, () => {
  bidQty.value = 1
  bidPriceDollar.value = ((bestBid.value || Math.max(1, floor.value - 1)) / 100).toFixed(2)
})

function stepBidQty(delta: number) {
  bidQty.value = Math.max(1, Math.trunc(Number(bidQty.value) || 1) + delta)
}

async function submitBuyOrderFromTab() {
  const price = bidPriceCents.value
  const q = Math.max(1, Math.trunc(Number(bidQty.value) || 1))
  if (!price) {
    const notify = preview ? preview.notify : app.showError
    notify('请输入有效的求购单价')
    return
  }
  if (!preview) {
    if (await market.submitLimit('buy', price, q)) {
      bidQty.value = 1
    }
    return
  }
  const res = preview.placeLimitOrder(sku.value, 'buy', price, q)
  if (res.error === 'noFunds') preview.notify('付费余额不足，无法发起求购')
  else if (res.error) preview.notify('请输入有效的价格与数量')
  else {
    preview.notify(`已发布求购：${money(price)} × ${q}`)
    bidQty.value = 1
  }
}

function fillFromOrderbook(side: 'buy' | 'sell', price: number) {
  tradeSide.value = side
  orderType.value = 'limit'
  limitPriceDollar.value = (price / 100).toFixed(2)
  flashTicket()
}

const pricePresets = computed(() => {
  if (tradeSide.value === 'sell') {
    return [
      { label: '抢卖一 −$0.01', price: Math.max(1, floor.value - 1) },
      { label: '跟地板价', price: floor.value },
      { label: '买一速卖', price: bestBid.value },
      { label: '24h 均价', price: quoteStats.value.avg },
    ]
  }
  return [
    { label: '抢买一 +$0.01', price: bestBid.value + 1 },
    { label: '跟买一价', price: bestBid.value },
    { label: '卖一速买', price: floor.value },
    { label: '24h 均价', price: quoteStats.value.avg },
  ]
})

function applyQuickPrice(centsVal: number) {
  limitPriceDollar.value = (Math.max(1, centsVal) / 100).toFixed(2)
}

function onQuickOrder(payload: { side: 'buy' | 'sell'; price: number }) {
  tradeSide.value = payload.side
  orderType.value = 'limit'
  limitPriceDollar.value = (payload.price / 100).toFixed(2)
  flashTicket()
  const notify = preview ? preview.notify : app.showSuccess
  notify(
    `已从 K 线带入${payload.side === 'buy' ? '限价买入' : '限价卖出'}价位 ${money(payload.price)}`,
  )
}

function selectSku(idx: number) {
  if (idx !== sku.value) {
    void router.push(`/market/${preview ? idx : encodeURIComponent(series.value[idx].code)}`)
  }
}

function sellerInitial(name: string): string {
  const cleaned = (name || '?').trim()
  return cleaned ? cleaned.charAt(0).toUpperCase() : '?'
}
</script>

<template>
  <PortalShell>
    <p v-if="!currentSeries">{{ t(loading ? 'common.loading' : 'assets.empty') }}</p>
    <div v-else class="buff-page">
      <MarketBroadcastBar @inspect="openProvenance" />
      <!-- Breadcrumb -->
      <nav class="buff-breadcrumb" aria-label="面包屑导航">
        <RouterLink class="crumb-link" :to="{ path: '/market', query: { sku: preview ? sku : code } }">
          交易市场
        </RouterLink>
        <span class="crumb-sep">/</span>
        <span class="crumb-current">{{ currentSeries.name }}</span>
      </nav>

      <!-- BUFF-style Dark Atmospheric Hero Header -->
      <section class="buff-hero">
        <div class="buff-hero-main">
          <!-- Left: Real Holographic Card Cover -->
          <div class="buff-hero-cover">
            <RewardCardHolographic v-if="heroHoloCard" :card="heroHoloCard" />
          </div>

          <!-- Right: SKU Identity, Notice, Reference Price & Actions -->
          <div class="buff-hero-info">
            <div class="buff-hero-title-row">
              <div>
                <h1 class="buff-hero-title">{{ currentSeries.name }}</h1>
                <div class="buff-hero-tags">
                  <span>类目：<b class="font-mono">{{ currentSeries.code }}</b></span>
                  <span class="tag-sep">|</span>
                  <span>
                    规格：
                    <b>{{ resetCard ? '7日消费重置卡' : `${number(Math.round(currentSeries.units / 10))} eToken` }}</b>
                  </span>
                  <span class="tag-sep">|</span>
                  <span>适用：<b>{{ currentSeries.displayLabel }}</b></span>
                  <span class="tag-sep">|</span>
                  <span>在售：<b>{{ totalStock }}</b> 张</span>
                  <template v-if="heroPattern">
                    <span class="tag-sep">|</span>
                    <span class="inline-flex items-center gap-1.5">
                      <i class="mat-dot" :style="{ background: heroPattern.material.swatch }" />
                      <b>{{ heroPattern.material.name }}</b> · {{ heroPattern.seedLabel }}
                    </span>
                  </template>
                </div>
              </div>
              <div class="buff-hero-meta-right">
                <span class="balance-pill">可用余额 {{ money(balance) }}</span>
              </div>
            </div>

            <div class="buff-notice-bar">
              <span class="notice-badge">说明</span>
              <span>仅展示未启用（封存）可交易卡片，购买后自动转入您的卡包，可在需要时手动激活使用或再次挂单转让。</span>
            </div>

            <div class="buff-hero-bottom">
              <div class="buff-price-group">
                <div class="buff-ref-price">
                  <small>参考地板价 |</small>
                  <strong>{{ floor ? money(floor) : '—' }}</strong>
                  <span
                    class="delta-chip"
                    :style="{ color: quoteStats.diff >= 0 ? upColor : downColor }"
                  >
                    {{ quoteStats.pct >= 0 ? '+' : '' }}{{ quoteStats.pct.toFixed(2) }}%
                  </span>
                </div>
                <div class="buff-sub-metrics">
                  <span>24h 均价 <b>{{ money(quoteStats.avg) }}</b></span>
                  <span>最高求购 <b>{{ bestBid ? money(bestBid) : '—' }}</b></span>
                  <span>24h 成交 <b>{{ quoteStats.vol }}</b></span>
                </div>
              </div>

              <div class="buff-hero-actions">
                <button type="button" class="hero-btn sell" @click="openSellInTicket">
                  我要出售 ({{ sealed.filter((c) => c.sku === sku).length }})
                </button>
                <button type="button" class="hero-btn bid" @click="openBidInTicket">
                  我要采购
                </button>
              </div>
            </div>
          </div>
        </div>

        <!-- Sibling SKU Switcher Pills (like BUFF wear-tier selector) -->
        <div class="buff-sku-pills" role="tablist" aria-label="切换在售类目">
          <button
            v-for="(s, i) in series"
            :key="s.code"
            type="button"
            class="sku-pill"
            :class="{ active: i === sku }"
            @click="selectSku(i)"
          >
            <span class="pill-dot" />
            <span class="pill-name">{{ s.name }}</span>
            <span v-if="i === sku && floor" class="pill-price">{{ money(floor) }}</span>
          </button>
        </div>
      </section>

      <!-- Single-SKU Trading Workbench: Left Orderbook/Listings + Right Sticky OrderTicket -->
      <div class="buff-workbench">
      <!-- BUFF-style Main Panel Card -->
      <section class="buff-panel">
        <!-- Tab Bar -->
        <div class="buff-tabs-bar">
          <div class="buff-tabs" role="tablist">
            <button
              type="button"
              role="tab"
              class="buff-tab"
              :class="{ active: activeTab === 'listings' }"
              @click="activeTab = 'listings'"
            >
              当前在售({{ asks.length }})
            </button>
            <button
              type="button"
              role="tab"
              class="buff-tab"
              :class="{ active: activeTab === 'bids' }"
              @click="activeTab = 'bids'"
            >
              采购({{ bidList.length }})
            </button>
            <button
              type="button"
              role="tab"
              class="buff-tab"
              :class="{ active: activeTab === 'trades' }"
              @click="activeTab = 'trades'"
            >
              成交记录
            </button>
            <button
              type="button"
              role="tab"
              class="buff-tab"
              :class="{ active: activeTab === 'chart' }"
              @click="activeTab = 'chart'"
            >
              价格走势
            </button>
          </div>

          <div class="buff-tabs-right">
            <button
              v-if="activeTab === 'chart'"
              type="button"
              class="color-toggle"
              @click="toggleColorMode"
            >
              <span class="dot-pair">
                <i :style="{ background: upColor }" />
                <i :style="{ background: downColor }" />
              </span>
              {{ cnColor ? '红涨绿跌' : '绿涨红跌' }}
            </button>
            <button
              type="button"
              class="sweep-btn"
              :disabled="busy || !asks.some((a) => !a.own)"
              @click="activeTab = 'chart'; tradeSide = 'buy'; orderType = 'market'"
            >
              批量购买
            </button>
          </div>
        </div>

        <!-- TAB 1: 当前在售 (BUFF-style Listing Table: Material Coating + Custom ID) -->
        <div v-if="activeTab === 'listings'" class="buff-tab-body">
          <div class="buff-filter-bar">
            <div class="filter-left">
              <input
                v-model="filterText"
                type="search"
                class="filter-input search"
                placeholder="搜索卖家 / 卡号 / 模板 / 材质"
              />
              <select v-model="filterMaterial" class="filter-select" aria-label="材质筛选">
                <option value="">全部材质</option>
                <option v-for="pack in MATERIAL_PACKS" :key="pack.id" :value="pack.id">
                  {{ pack.name }}
                </option>
              </select>
              <select v-model="filterIdKind" class="filter-select" aria-label="ID 类型筛选">
                <option value="">全部 ID</option>
                <option value="numeric">纯数字</option>
                <option value="alpha">纯英文</option>
                <option value="mixed">混合</option>
                <option value="chinese">中文</option>
              </select>
              <div class="price-range">
                <input
                  v-model="minPriceInput"
                  type="number"
                  min="0"
                  step="0.01"
                  class="filter-input price"
                  placeholder="$ 最低价"
                />
                <span class="range-sep">–</span>
                <input
                  v-model="maxPriceInput"
                  type="number"
                  min="0"
                  step="0.01"
                  class="filter-input price"
                  placeholder="$ 最高价"
                />
              </div>
              <button
                v-if="filterText || filterMaterial || filterIdKind || minPriceInput || maxPriceInput"
                type="button"
                class="filter-reset"
                @click="resetFilters"
              >
                重置
              </button>
            </div>
            <div class="filter-right">
              <select v-model="sortBy" class="filter-select" aria-label="排序方式">
                <option value="price_asc">价格最低优先</option>
                <option value="price_desc">价格最高优先</option>
                <option value="seed_asc">模板编号升序</option>
                <option value="newest">最新上架</option>
              </select>
            </div>
          </div>

          <div class="buff-table-wrap">
            <table class="buff-table">
              <thead>
                <tr>
                  <th class="col-item">物品 / 卡片 ID</th>
                  <th class="col-wear">封面涂装 / 模板</th>
                  <th class="col-seller">卖家</th>
                  <th class="col-price">价格</th>
                  <th class="col-action">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="a in filteredAsks"
                  :key="a.id"
                  class="buff-row"
                  :class="{ 'is-selected': selectedOffer?.id === a.id }"
                  @click="selectAskRow(a)"
                >
                  <td class="col-item">
                    <div class="item-cell">
                      <div class="item-thumb">
                        <RewardCardHolographic :card="buildRowHoloCard(a)" compact />
                      </div>
                      <div class="item-meta">
                        <b class="item-title">{{ a.title || currentSeries.name }}</b>
                        <div class="item-id-row">
                          <button
                            type="button"
                            class="item-code item-code-btn"
                            title="点击溯源此卡链路"
                            @click.stop="openProvenance(a.cardCode || String(a.cardId))"
                          >
                            {{ a.cardCode || `#${a.id}` }}
                          </button>
                          <span class="id-kind-pill" :class="a.idMeta.kind">{{ a.idMeta.kindLabel }}</span>
                          <span
                            v-for="badge in a.idMeta.badges"
                            :key="badge"
                            class="id-special-pill"
                          >
                            {{ badge }}
                          </span>
                        </div>
                      </div>
                    </div>
                  </td>
                  <td class="col-wear">
                    <div class="pattern-cell">
                      <div class="pattern-top">
                        <i class="mat-dot lg" :style="{ background: a.pattern.material.swatch }" />
                        <b class="pattern-name">{{ a.pattern.material.name }}</b>
                        <span class="seed-pill">{{ a.pattern.seedLabel }}</span>
                      </div>
                      <div class="pattern-sub">
                        <span class="sealed-tag">封存满额</span>
                        <span>{{ resetCard ? '7日消费重置卡' : `${number(Math.round((a.totalUnits || currentSeries.units) / 10))} eToken` }}</span>
                      </div>
                    </div>
                  </td>
                  <td class="col-seller">
                    <div class="seller-cell">
                      <span class="seller-avatar">{{ sellerInitial(a.seller) }}</span>
                      <span class="seller-name">{{ a.seller }}</span>
                    </div>
                  </td>
                  <td class="col-price">
                    <strong class="row-price">{{ money(a.price) }}</strong>
                  </td>
                  <td class="col-action">
                    <button
                      type="button"
                      class="buff-buy-btn"
                      :class="{ own: !!a.own }"
                      :disabled="busy || !!a.own"
                      @click="quickBuyAsk(a)"
                    >
                      {{ a.own ? '我的挂单' : '购买' }}
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
            <div v-if="!filteredAsks.length" class="buff-empty">
              暂无符合筛选条件的在售卡片
            </div>
          </div>
        </div>

        <!-- TAB 2: 采购 (Real Buy Orders Panel + Inline Submit Form) -->
        <div v-else-if="activeTab === 'bids'" class="buff-tab-body">
          <form
            class="bid-composer"
            :class="{ flashed: ticketFlash }"
            @submit.prevent="submitBuyOrderFromTab"
          >
            <div class="bid-composer-head">
              <div>
                <h3>发起求购单</h3>
                <p>下单后将冻结对应付费余额；有卖家按此价供货时自动成交，可随时撤单解冻。</p>
              </div>
              <span class="bid-balance">可用余额 {{ money(balance) }}</span>
            </div>

            <div class="bid-composer-grid">
              <div class="bid-field">
                <label for="bid-price-input">求购单价 ($)</label>
                <input
                  id="bid-price-input"
                  v-model="bidPriceDollar"
                  type="number"
                  step="0.01"
                  min="0.01"
                  class="bid-input"
                  placeholder="0.00"
                  required
                />
              </div>

              <div class="bid-field">
                <label for="bid-qty-input">求购数量 (张)</label>
                <div class="stepper">
                  <button
                    type="button"
                    aria-label="减少数量"
                    :disabled="bidQty <= 1"
                    @click="stepBidQty(-1)"
                  >
                    −
                  </button>
                  <input id="bid-qty-input" v-model.number="bidQty" type="number" min="1" required />
                  <button type="button" aria-label="增加数量" @click="stepBidQty(1)">
                    <Icon name="plus" size="sm" />
                  </button>
                </div>
              </div>

              <div class="bid-field summary">
                <span class="bid-label">预计冻结</span>
                <strong class="bid-total" :class="{ warn: bidTotalCents > balance }">
                  {{ money(bidTotalCents) }}
                </strong>
              </div>

              <div class="bid-field action">
                <button
                  type="submit"
                  class="bid-submit-btn"
                  :disabled="busy || !bidPriceCents || bidTotalCents > balance"
                >
                  {{ bidTotalCents > balance ? '余额不足' : '发布求购单' }}
                </button>
              </div>
            </div>

            <div class="bid-presets" role="group" aria-label="快捷求购定价">
              <span class="preset-label">快捷定价</span>
              <button
                v-for="preset in bidPresets"
                :key="preset.label"
                type="button"
                class="bid-preset-chip"
                :class="{ active: bidPriceCents === preset.price }"
                @click="bidPriceDollar = (preset.price / 100).toFixed(2)"
              >
                {{ preset.label }} <b>{{ money(preset.price) }}</b>
              </button>
            </div>
          </form>

          <div v-if="skuOrders.length" class="my-bids-bar">
            <span class="my-bids-title">我的当前求购 ({{ skuOrders.length }})</span>
            <div class="my-bids-list">
              <div v-for="ord in skuOrders" :key="ord.id" class="my-bid-chip">
                <span>{{ money(ord.price) }} × {{ ord.qty }} 张</span>
                <button
                  type="button"
                  class="my-bid-cancel"
                  :disabled="busy"
                  @click="market.cancelOrder(ord.id)"
                >
                  撤单
                </button>
              </div>
            </div>
          </div>

          <div class="buff-table-wrap">
            <table class="buff-table">
              <thead>
                <tr>
                  <th class="col-seller">买家</th>
                  <th class="col-wear">求购数量</th>
                  <th class="col-price">求购单价</th>
                  <th class="col-action">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="b in bidList" :key="b.id" class="buff-row">
                  <td class="col-seller">
                    <div class="seller-cell">
                      <span class="seller-avatar buyer">{{ sellerInitial(b.buyer) }}</span>
                      <span class="seller-name">{{ b.buyer }}</span>
                    </div>
                  </td>
                  <td class="col-wear">
                    <span class="font-mono text-sm font-semibold">{{ b.qty }} 张</span>
                  </td>
                  <td class="col-price">
                    <strong class="row-price bid">{{ money(b.price) }}</strong>
                  </td>
                  <td class="col-action">
                    <button
                      v-if="b.own"
                      type="button"
                      class="buff-buy-btn cancel-bid"
                      :disabled="busy"
                      @click="market.cancelOrder(b.id)"
                    >
                      撤单
                    </button>
                    <button
                      v-else
                      type="button"
                      class="buff-buy-btn sell-to-bid"
                      :disabled="busy"
                      @click="activeTab = 'chart'; fillFromOrderbook('sell', b.price)"
                    >
                      供货卖出
                    </button>
                  </td>
                </tr>
              </tbody>
            </table>
            <div v-if="!bidList.length" class="buff-empty">
              当前暂无求购订单，你可以直接在上方填写单价与数量发起第一笔求购
            </div>
          </div>
        </div>

        <!-- TAB 3: 成交记录 -->
        <div v-else-if="activeTab === 'trades'" class="buff-tab-body">
          <div class="buff-table-wrap">
            <table class="buff-table">
              <thead>
                <tr>
                  <th>成交时间</th>
                  <th>物品</th>
                  <th class="text-right">成交数量</th>
                  <th class="text-right">成交价格</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(tr, idx) in recentTrades" :key="tr.time + '-' + idx" class="buff-row">
                  <td class="font-mono text-xs text-[var(--muted)]">{{ stamp(tr.time) }}</td>
                  <td class="font-medium">{{ currentSeries.name }}</td>
                  <td class="text-right font-mono">{{ tr.qty }} 张</td>
                  <td class="text-right">
                    <strong class="font-mono" :style="{ color: tr.up ? upColor : downColor }">
                      {{ money(tr.price) }}
                    </strong>
                  </td>
                </tr>
              </tbody>
            </table>
            <div v-if="!recentTrades.length" class="buff-empty">
              暂无成交记录
            </div>
          </div>
        </div>

        <!-- TAB 4: 价格走势 (Full K-Line Terminal + Order Ticket + Alerts) -->
        <div v-else class="buff-tab-body chart-tab-body">
          <div class="terminal-grid">
            <div class="main-col">
              <section class="chart-panel">
                <CandleChart
                  :tape="fullTape"
                  :bars="preview ? undefined : bars"
                  @update:period="period = $event"
                  :cn-color="cnColor"
                  :alerts="skuAlerts"
                  :orders="skuOrders"
                  @quick-order="onQuickOrder"
                  @add-alert="market.addAlert"
                  @remove-alert="market.removeAlert"
                />
              </section>

              <section class="dual-book-panel">
                <div class="dual-book-head">
                  <div class="flex items-center gap-2">
                    <h3>买卖盘口深度</h3>
                    <span class="spread-pill">价差 {{ money(spread) }}</span>
                  </div>
                  <div class="power-bar-wrap" aria-label="买卖盘力道对比">
                    <span :style="{ color: upColor }">买盘 {{ bidPowerPct }}%</span>
                    <div class="power-track">
                      <i :style="{ width: bidPowerPct + '%', background: upColor }" />
                      <i :style="{ width: 100 - bidPowerPct + '%', background: downColor }" />
                    </div>
                    <span :style="{ color: downColor }">卖盘 {{ 100 - bidPowerPct }}%</span>
                  </div>
                </div>

                <div class="dual-book-grid">
                  <div class="book-side">
                    <div class="book-cols">
                      <span>买盘档位</span>
                      <span>买家</span>
                      <span class="text-right">求购价 / 数量</span>
                    </div>
                    <div class="book-rows">
                      <div
                        v-for="row in bidDepth"
                        :key="row.id"
                        class="book-row"
                        @click="fillFromOrderbook('sell', row.price)"
                      >
                        <span
                          class="depth-bar left-bar"
                          :style="{ width: row.barPct + '%', background: upColor + '1c' }"
                        />
                        <span class="cell rank-cell">
                          <span class="rank-tag">买{{ row.rank }}</span>
                          <span v-if="row.own" class="own-dot" title="我的挂单" />
                        </span>
                        <span class="cell peer-cell">{{ row.buyer }}</span>
                        <span class="cell right-cell">
                          <b :style="{ color: upColor }">{{ money(row.price) }}</b>
                          <span class="qty-num">{{ row.qty }}</span>
                        </span>
                      </div>
                    </div>
                  </div>

                  <div class="book-side">
                    <div class="book-cols">
                      <span>卖盘档位 / 挂单价</span>
                      <span>卖家</span>
                      <span class="text-right">数量 / 操作</span>
                    </div>
                    <div class="book-rows">
                      <div
                        v-for="row in askDepth"
                        :key="row.id"
                        class="book-row"
                        @click="fillFromOrderbook('buy', row.price)"
                      >
                        <span
                          class="depth-bar right-bar"
                          :style="{ width: row.barPct + '%', background: downColor + '1c' }"
                        />
                        <span class="cell price-cell">
                          <span class="rank-tag">卖{{ row.rank }}</span>
                          <b :style="{ color: downColor }">{{ money(row.price) }}</b>
                        </span>
                        <span class="cell peer-cell">{{ row.seller }}</span>
                        <span class="cell right-cell">
                          <span class="qty-num">{{ row.qty }}</span>
                          <button
                            type="button"
                            class="micro-buy"
                            :disabled="busy || !!row.own"
                            @click.stop="quickBuyAsk(row)"
                          >
                            {{ row.own ? '我的' : '买' }}
                          </button>
                        </span>
                      </div>
                    </div>
                  </div>
                </div>
              </section>
            </div>

            <aside class="side-stack">
              <form
                class="order-ticket"
                :class="{ flashed: ticketFlash }"
                @submit.prevent="submitOrder"
              >
                <div class="side-tabs" role="tablist">
                  <button
                    type="button"
                    role="tab"
                    class="side-tab buy"
                    :class="{ active: tradeSide === 'buy' }"
                    @click="tradeSide = 'buy'"
                  >
                    买入
                  </button>
                  <button
                    type="button"
                    role="tab"
                    class="side-tab sell"
                    :class="{ active: tradeSide === 'sell' }"
                    @click="tradeSide = 'sell'; orderType = 'limit'"
                  >
                    卖出
                  </button>
                </div>

                <div class="mode-row">
                  <button
                    v-if="tradeSide === 'buy'"
                    type="button"
                    class="mode-chip"
                    :class="{ active: orderType === 'market' }"
                    @click="orderType = 'market'"
                  >
                    市价扫货
                  </button>
                  <button
                    type="button"
                    class="mode-chip"
                    :class="{ active: orderType === 'limit' }"
                    @click="orderType = 'limit'"
                  >
                    {{ tradeSide === 'buy' ? '限价买单' : '限价挂卖' }}
                  </button>
                  <small class="ml-auto text-[11px] text-[var(--muted)]">
                    <template v-if="tradeSide === 'buy'">余额 {{ money(balance) }}</template>
                    <template v-else>可卖封存 {{ sealedOfSku.length }} 张</template>
                  </small>
                </div>

                <template v-if="orderType === 'limit'">
                  <div class="ticket-row">
                    <label for="limit-price-input">委托单价 ($)</label>
                    <input
                      id="limit-price-input"
                      v-model="limitPriceDollar"
                      type="number"
                      step="0.01"
                      min="0.01"
                      class="price-input"
                      required
                    />
                  </div>

                  <div class="quick-price-grid" role="group" aria-label="一键定价">
                    <button
                      v-for="preset in pricePresets"
                      :key="preset.label"
                      type="button"
                      class="qp-btn"
                      :class="{ active: limitPriceCents === preset.price }"
                      @click="applyQuickPrice(preset.price)"
                    >
                      <span>{{ preset.label }}</span>
                      <b>{{ money(preset.price) }}</b>
                    </button>
                  </div>
                </template>

                <div class="ticket-row">
                  <div class="flex items-center gap-2">
                    <label for="sku-sweep-qty">{{ tradeSide === 'sell' ? '卖出数量' : t('portal.qty') }}</label>
                    <button
                      v-if="tradeSide === 'sell' && sealedOfSku.length > 0"
                      type="button"
                      class="max-qty-chip"
                      @click="qty = sealedOfSku.length"
                    >
                      全部 {{ sealedOfSku.length }}
                    </button>
                  </div>
                  <div class="stepper">
                    <button
                      type="button"
                      :aria-label="t('portal.decrease')"
                      :disabled="qty <= 1"
                      @click="step(-1)"
                    >
                      −
                    </button>
                    <input id="sku-sweep-qty" v-model.number="qty" type="number" min="1" required />
                    <button type="button" :aria-label="t('portal.increase')" @click="step(1)">
                      <Icon name="plus" size="sm" />
                    </button>
                  </div>
                </div>

                <div class="ticket-row">
                  <span>{{ orderType === 'market' ? t('portal.estimate') : '委托总额' }}</span>
                  <strong class="ticket-total" aria-live="polite">
                    <template v-if="tradeSide === 'buy' && orderType === 'market'">
                      {{ marketQuote.error && marketQuote.error !== 'noFunds' ? '—' : money(marketQuote.total) }}
                    </template>
                    <template v-else>{{ money(limitTotal) }}</template>
                  </strong>
                </div>

                <button
                  class="order-submit"
                  :class="tradeSide"
                  type="submit"
                  :disabled="
                    busy || (tradeSide === 'buy' && orderType === 'market' && !!marketQuote.error) ||
                    (tradeSide === 'sell' && sealedOfSku.length < qty)
                  "
                >
                  <template v-if="tradeSide === 'buy' && orderType === 'market'">
                    {{ marketQuote.error ? t('portal.' + marketQuote.error) : '市价立即买入' }}
                  </template>
                  <template v-else-if="tradeSide === 'buy'">提交限价买单</template>
                  <template v-else>{{ sealedOfSku.length < qty ? '封存库存不足' : '提交限价卖单' }}</template>
                </button>

                <div v-if="skuOrders.length" class="active-orders">
                  <div class="sub-head"><span>当前委托 ({{ skuOrders.length }})</span></div>
                  <div v-for="ord in skuOrders" :key="ord.id" class="order-item">
                    <span :style="{ color: ord.side === 'buy' ? upColor : downColor }">
                      {{ ord.side === 'buy' ? '买' : '卖' }} {{ money(ord.price) }} × {{ ord.qty }}
                    </span>
                    <button type="button" class="mini-link" @click="market.cancelOrder(ord.id)">撤单</button>
                  </div>
                </div>
              </form>

              <section class="alerts-panel">
                <div class="panel-head">
                  <h3>价格预警标记</h3>
                  <small>K 线右键添加</small>
                </div>
                <div v-if="skuAlerts.length" class="alerts-list">
                  <div
                    v-for="al in skuAlerts"
                    :key="al.id"
                    class="alert-row"
                    :class="{ triggered: al.triggered }"
                  >
                    <div class="min-w-0 flex-1">
                      <div class="flex items-center gap-1.5">
                        <b class="font-mono text-xs">{{ money(al.price) }}</b>
                        <span class="alert-dir">{{ al.direction === 'above' ? '涨破' : '跌破' }}</span>
                        <span v-if="al.triggered" class="alert-done">已触发</span>
                      </div>
                      <div class="alert-channels">
                        <span v-if="al.inApp">平台内</span>
                        <span v-if="al.email">邮箱</span>
                      </div>
                    </div>
                    <button type="button" class="mini-link" @click="market.removeAlert(al.id)">删除</button>
                  </div>
                </div>
                <p v-else class="text-xs text-[var(--muted)]">
                  在 K 线图任意价位点击鼠标右键，即可添加价格预警线。
                </p>
              </section>
            </aside>
          </div>
        </div>
      </section>

      <!-- Sticky Unified OrderTicket -->
      <div class="buff-ticket-sticky">
        <MarketOrderTicket
          v-model:side="ticketSide"
          v-model:buy-mode="ticketBuyMode"
          :selected-offer="selectedOffer"
          :floor-cents="floor"
          :best-bid-cents="bestBid"
          :avg24h-cents="quoteStats.avg"
          :preset-price-cents="ticketPresetPrice"
          @clear-offer="selectedOffer = null"
          @open-manage="managing = true"
        />
      </div>
      </div>

      <ManageListings v-if="managing" @close="managing = false" />
      <CardProvenanceModal :open="provenanceOpen" :code="provenanceCode" @close="provenanceOpen = false" />
    </div>
  </PortalShell>
</template>

<style scoped>
.item-code-btn {
  background: transparent;
  border: 0;
  padding: 0;
  cursor: pointer;
  text-decoration: underline dotted rgba(56, 189, 248, 0.5);
  text-underline-offset: 2px;
}
.item-code-btn:hover {
  color: #38bdf8;
}
.buff-workbench {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 356px;
  gap: 16px;
  align-items: start;
}
.buff-ticket-sticky {
  position: sticky;
  top: 16px;
}
.buff-row {
  cursor: pointer;
}
.buff-row.is-selected {
  background: rgba(37, 99, 235, 0.14) !important;
  outline: 1px solid rgba(59, 130, 246, 0.45);
}
@media (max-width: 1120px) {
  .buff-workbench {
    grid-template-columns: 1fr;
  }
  .buff-ticket-sticky {
    position: static;
  }
}
.buff-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
  max-width: 100%;
  box-sizing: border-box;
}

.buff-breadcrumb {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--muted);
}

.crumb-link:hover {
  color: var(--accent);
}

.crumb-current {
  color: var(--text);
  font-weight: 500;
}

/* BUFF-style Dark Atmospheric Hero Header */
.buff-hero {
  border-radius: 16px;
  overflow: hidden;
  background:
    radial-gradient(ellipse at 12% 35%, rgba(56, 189, 248, 0.16), transparent 50%),
    radial-gradient(ellipse at 85% 20%, rgba(245, 158, 11, 0.14), transparent 55%),
    linear-gradient(135deg, #0f172a 0%, #172033 55%, #0c1322 100%);
  border: 1px solid rgba(148, 163, 184, 0.2);
  color: #f8fafc;
  box-shadow: 0 18px 40px -24px rgba(2, 6, 23, 0.75);
}

.buff-hero-main {
  display: grid;
  grid-template-columns: 280px minmax(0, 1fr);
  gap: 24px;
  align-items: center;
  padding: 22px 24px 18px;
}

.buff-hero-cover {
  width: 100%;
  max-width: 280px;
}

.buff-hero-info {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.buff-hero-title-row {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.buff-hero-title {
  font-size: 24px;
  font-weight: 700;
  letter-spacing: -0.02em;
  color: #ffffff;
  line-height: 1.2;
}

.buff-hero-tags {
  margin-top: 6px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: #94a3b8;
}

.buff-hero-tags b {
  color: #e2e8f0;
  font-weight: 600;
}

.tag-sep {
  opacity: 0.35;
}

.balance-pill {
  font-size: 12px;
  padding: 5px 10px;
  border-radius: 8px;
  color: #cbd5e1;
  background: rgba(255, 255, 255, 0.08);
  border: 1px solid rgba(255, 255, 255, 0.12);
  font-variant-numeric: tabular-nums;
}

.buff-notice-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-radius: 8px;
  font-size: 12px;
  color: #fcd34d;
  background: rgba(245, 158, 11, 0.12);
  border: 1px solid rgba(245, 158, 11, 0.25);
}

.notice-badge {
  flex: none;
  font-size: 11px;
  font-weight: 700;
  padding: 1px 6px;
  border-radius: 4px;
  color: #0f172a;
  background: #f59e0b;
}

.buff-hero-bottom {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  margin-top: 2px;
}

.buff-price-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.buff-ref-price {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 8px;
}

.buff-ref-price small {
  font-size: 12px;
  color: #94a3b8;
}

.buff-ref-price strong {
  font-size: 28px;
  font-weight: 800;
  color: #fbbf24;
  font-variant-numeric: tabular-nums;
  line-height: 1;
}

.delta-chip {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  font-weight: 600;
}

.buff-sub-metrics {
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
  font-size: 12px;
  color: #94a3b8;
}

.buff-sub-metrics b {
  color: #f1f5f9;
  font-variant-numeric: tabular-nums;
}

.buff-hero-actions {
  display: flex;
  gap: 10px;
}

.hero-btn {
  min-width: 108px;
  height: 36px;
  padding: 0 16px;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 600;
  color: #ffffff;
  transition: filter 0.16s ease, transform 0.16s ease;
}

.hero-btn:hover {
  filter: brightness(1.08);
  transform: translateY(-1px);
}

.hero-btn.sell {
  background: #4776c9;
}

.hero-btn.bid {
  background: #be3b4f;
}

/* Sibling SKU Switcher Pills */
.buff-sku-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  padding: 12px 24px 16px;
  background: rgba(2, 6, 23, 0.35);
  border-top: 1px solid rgba(148, 163, 184, 0.16);
}

.sku-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 6px 12px;
  border-radius: 6px;
  font-size: 12px;
  color: #cbd5e1;
  background: rgba(255, 255, 255, 0.06);
  border: 1px solid rgba(255, 255, 255, 0.14);
  transition: all 0.15s ease;
}

.sku-pill:hover {
  background: rgba(255, 255, 255, 0.12);
  color: #ffffff;
}

.sku-pill.active {
  background: #4776c9;
  border-color: #60a5fa;
  color: #ffffff;
  font-weight: 600;
}

.pill-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: currentColor;
  opacity: 0.7;
}

.pill-price {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11.5px;
  opacity: 0.92;
}

/* Main Panel Card */
.buff-panel {
  border-radius: 14px;
  background: var(--surface);
  border: 1px solid var(--line);
  overflow: hidden;
  min-width: 0;
  max-width: 100%;
  box-sizing: border-box;
}

.buff-tabs-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 12px;
  padding: 0 16px;
  background: #141c2f;
  border-bottom: 1px solid rgba(148, 163, 184, 0.16);
  min-width: 0;
  box-sizing: border-box;
}

.buff-tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 2px;
  min-width: 0;
}

.buff-tab {
  position: relative;
  padding: 12px 14px;
  font-size: 13px;
  font-weight: 500;
  color: #94a3b8;
  background: transparent;
  transition: color 0.16s ease;
  white-space: nowrap;
}

.buff-tab:hover {
  color: #e2e8f0;
}

.buff-tab.active {
  color: #ffffff;
  font-weight: 600;
}

.buff-tab.active::after {
  content: '';
  position: absolute;
  left: 14px;
  right: 14px;
  bottom: 0;
  height: 3px;
  border-radius: 3px 3px 0 0;
  background: #4776c9;
}

.buff-tabs-right {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 6px 0;
}

.sweep-btn {
  padding: 6px 14px;
  border-radius: 6px;
  font-size: 12.5px;
  font-weight: 600;
  color: #ffffff;
  background: #4776c9;
}

.sweep-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.buff-tab-body {
  padding: 14px 18px 18px;
}

/* Filter Toolbar */
.buff-filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-bottom: 12px;
}

.filter-left,
.filter-right {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.filter-input,
.filter-select {
  height: 32px;
  padding: 0 10px;
  border-radius: 6px;
  font-size: 12.5px;
  color: var(--text);
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.filter-input.search {
  width: 190px;
}

.filter-input.price {
  width: 92px;
  font-variant-numeric: tabular-nums;
}

.price-range {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.range-sep {
  color: var(--muted);
}

.filter-reset {
  font-size: 12px;
  color: var(--accent);
  padding: 0 6px;
}

/* BUFF-style Listing Table */
.buff-table-wrap {
  width: 100%;
  max-width: 100%;
  overflow-x: auto;
  box-sizing: border-box;
}

.buff-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 13px;
}

.buff-table thead th {
  text-align: left;
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
  padding: 10px 10px;
  border-bottom: 1px solid var(--line);
  white-space: nowrap;
}

.buff-row {
  border-bottom: 1px solid var(--line);
  transition: background 0.14s ease;
}

.buff-row:hover {
  background: var(--surface-2);
}

.buff-table td {
  padding: 11px 10px;
  vertical-align: middle;
}

.item-cell {
  display: flex;
  align-items: center;
  gap: 11px;
  min-width: 0;
}

.item-thumb {
  width: 88px;
  flex: none;
}

.item-meta {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.item-title {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.item-id-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
}

.item-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11.5px;
  color: var(--muted);
}

.id-kind-pill {
  font-size: 10.5px;
  padding: 1px 6px;
  border-radius: 4px;
  color: #cbd5e1;
  background: rgba(148, 163, 184, 0.14);
  border: 1px solid rgba(148, 163, 184, 0.2);
}

.id-kind-pill.numeric {
  color: #7dd3fc;
  background: rgba(14, 165, 233, 0.14);
  border-color: rgba(14, 165, 233, 0.28);
}

.id-kind-pill.alpha {
  color: #c4b5fd;
  background: rgba(139, 92, 246, 0.14);
  border-color: rgba(139, 92, 246, 0.28);
}

.id-kind-pill.chinese {
  color: #fda4af;
  background: rgba(244, 63, 94, 0.14);
  border-color: rgba(244, 63, 94, 0.28);
}

.id-special-pill {
  font-size: 10px;
  font-weight: 700;
  padding: 1px 5px;
  border-radius: 4px;
  color: #fde68a;
  background: rgba(245, 158, 11, 0.18);
  border: 1px solid rgba(245, 158, 11, 0.35);
}

/* Material Coating / Pattern Seed Cell */
.mat-dot {
  width: 9px;
  height: 9px;
  border-radius: 999px;
  display: inline-block;
  flex: none;
}

.mat-dot.lg {
  width: 11px;
  height: 11px;
}

.pattern-cell {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 165px;
}

.pattern-top {
  display: flex;
  align-items: center;
  gap: 6px;
}

.pattern-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.seed-pill {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  font-weight: 600;
  padding: 1px 6px;
  border-radius: 5px;
  color: var(--accent);
  background: var(--tint);
  border: 1px solid var(--line-strong);
}

.pattern-sub {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--muted);
}

.sealed-tag {
  font-size: 10.5px;
  padding: 0 5px;
  border-radius: 4px;
  color: #34d399;
  background: rgba(16, 185, 129, 0.12);
  border: 1px solid rgba(16, 185, 129, 0.28);
}

/* Seller Cell */
.seller-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}

.seller-avatar {
  width: 28px;
  height: 28px;
  border-radius: 999px;
  display: grid;
  place-items: center;
  font-size: 12px;
  font-weight: 700;
  color: #ffffff;
  background: linear-gradient(135deg, #334155, #64748b);
  flex: none;
}

.seller-avatar.buyer {
  background: linear-gradient(135deg, #0f766e, #10b981);
}

.seller-name {
  font-size: 13px;
  color: var(--text);
  white-space: nowrap;
}

.col-price,
.col-action {
  white-space: nowrap;
}

.row-price {
  font-size: 17px;
  font-weight: 700;
  color: #f59e0b;
  font-variant-numeric: tabular-nums;
}

.row-price.bid {
  color: #10b981;
}

.buff-buy-btn {
  min-width: 78px;
  height: 32px;
  padding: 0 16px;
  border-radius: 5px;
  font-size: 13px;
  font-weight: 600;
  color: #ffffff;
  background: #4776c9;
  transition: filter 0.14s ease;
}

.buff-buy-btn:hover:not(:disabled) {
  filter: brightness(1.1);
}

.buff-buy-btn.sell-to-bid {
  background: #10b981;
}

.buff-buy-btn.cancel-bid {
  background: #334155;
  color: #f8fafc;
}

.buff-buy-btn.cancel-bid:hover:not(:disabled) {
  background: #be3b4f;
}

/* Inline Buy Order (求购) Composer inside 采购 tab */
.bid-composer {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px 18px;
  margin-bottom: 14px;
  border-radius: 12px;
  background: var(--surface-2);
  border: 1px solid var(--line);
  transition: box-shadow 0.2s ease, border-color 0.2s ease;
}

.bid-composer.flashed {
  border-color: #be3b4f;
  box-shadow: 0 0 0 2px rgba(190, 59, 79, 0.28);
}

.bid-composer-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px 14px;
}

.bid-composer-head h3 {
  font-size: 14.5px;
  font-weight: 700;
  color: var(--text);
}

.bid-composer-head p {
  font-size: 12px;
  color: var(--muted);
  margin-top: 2px;
}

.bid-balance {
  font-size: 12px;
  padding: 4px 10px;
  border-radius: 7px;
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--line);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.bid-composer-grid {
  display: grid;
  grid-template-columns: minmax(130px, 1fr) minmax(140px, 1fr) minmax(110px, auto) minmax(128px, auto);
  gap: 12px;
  align-items: end;
}

.bid-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.bid-field label,
.bid-label {
  font-size: 12px;
  color: var(--muted);
}

.bid-input {
  height: 36px;
  width: 100%;
  padding: 0 12px;
  border-radius: 8px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 14px;
  font-weight: 700;
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--line-strong);
  font-variant-numeric: tabular-nums;
}

.bid-field.summary {
  padding-bottom: 4px;
}

.bid-total {
  font-size: 18px;
  font-weight: 800;
  color: #fbbf24;
  font-variant-numeric: tabular-nums;
  line-height: 1.2;
}

.bid-total.warn {
  color: #ef4444;
}

.bid-submit-btn {
  height: 36px;
  padding: 0 20px;
  border-radius: 8px;
  font-size: 13px;
  font-weight: 700;
  color: #ffffff;
  background: #be3b4f;
  white-space: nowrap;
  transition: filter 0.15s ease;
}

.bid-submit-btn:hover:not(:disabled) {
  filter: brightness(1.08);
}

.bid-submit-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.bid-presets {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.preset-label {
  font-size: 11.5px;
  color: var(--muted);
  margin-right: 2px;
}

.bid-preset-chip {
  font-size: 11.5px;
  padding: 3px 9px;
  border-radius: 6px;
  color: var(--muted);
  background: var(--surface);
  border: 1px solid var(--line);
  font-variant-numeric: tabular-nums;
}

.bid-preset-chip b {
  color: var(--text);
  margin-left: 3px;
}

.bid-preset-chip.active {
  color: #fda4af;
  border-color: #be3b4f;
  background: rgba(190, 59, 79, 0.14);
}

.my-bids-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  padding: 10px 14px;
  margin-bottom: 12px;
  border-radius: 10px;
  background: rgba(16, 185, 129, 0.08);
  border: 1px solid rgba(16, 185, 129, 0.25);
}

.my-bids-title {
  font-size: 12px;
  font-weight: 600;
  color: #34d399;
  white-space: nowrap;
}

.my-bids-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.my-bid-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 4px 10px;
  border-radius: 999px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--line);
}

.my-bid-cancel {
  font-size: 11px;
  font-weight: 600;
  color: #fda4af;
  padding: 0 4px;
}

.my-bid-cancel:hover:not(:disabled) {
  color: #f43f5e;
}

@media (max-width: 780px) {
  .bid-composer-grid {
    grid-template-columns: 1fr 1fr;
  }
}

.buff-buy-btn.own,
.buff-buy-btn:disabled {
  background: var(--surface-2);
  color: var(--muted);
  border: 1px solid var(--line);
  cursor: default;
}

.buff-empty {
  padding: 36px 12px;
  text-align: center;
  font-size: 13px;
  color: var(--muted);
}

/* Chart Tab Styles */
.color-toggle {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 5px 10px;
  border-radius: 7px;
  font-size: 12px;
  color: #cbd5e1;
  background: rgba(255, 255, 255, 0.08);
  border: 1px solid rgba(255, 255, 255, 0.14);
}

.dot-pair {
  display: inline-flex;
  gap: 3px;
}

.dot-pair i {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  display: block;
}

.terminal-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 326px;
  gap: 16px;
  align-items: start;
}

.main-col {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

.chart-panel,
.dual-book-panel,
.order-ticket,
.alerts-panel {
  padding: 14px 16px;
  border-radius: 12px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.dual-book-panel,
.order-ticket,
.alerts-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.dual-book-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.dual-book-head h3,
.panel-head h3 {
  font-size: 14px;
  font-weight: 600;
}

.spread-pill {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 6px;
  color: var(--muted);
  background: var(--surface);
  border: 1px solid var(--line);
}

.power-bar-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 11.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.power-track {
  width: 120px;
  height: 6px;
  border-radius: 999px;
  overflow: hidden;
  display: flex;
  gap: 2px;
}

.power-track i {
  display: block;
  height: 100%;
}

.dual-book-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 16px;
}

.book-side {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.book-cols {
  display: grid;
  grid-template-columns: 1.05fr 0.8fr 1.15fr;
  font-size: 11px;
  color: var(--muted);
  padding: 0 6px;
}

.book-rows {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.book-row {
  position: relative;
  display: grid;
  grid-template-columns: 1.05fr 0.8fr 1.15fr;
  align-items: center;
  padding: 6px 8px;
  border-radius: 8px;
  overflow: hidden;
  font-size: 12px;
  cursor: pointer;
}

.book-row:hover {
  background: var(--surface);
}

.depth-bar {
  position: absolute;
  top: 0;
  bottom: 0;
  pointer-events: none;
  border-radius: 6px;
}

.depth-bar.left-bar { right: 0; }
.depth-bar.right-bar { left: 0; }

.cell { position: relative; z-index: 1; }
.rank-cell, .price-cell { display: flex; align-items: center; gap: 6px; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
.rank-tag { font-size: 10.5px; color: var(--muted); }
.own-dot { width: 6px; height: 6px; border-radius: 999px; background: var(--accent); }
.peer-cell { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.right-cell { display: flex; align-items: center; justify-content: flex-end; gap: 8px; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-variant-numeric: tabular-nums; }
.micro-buy { padding: 2px 8px; border-radius: 6px; font-size: 11px; font-weight: 600; color: var(--accent); background: var(--tint); border: 1px solid var(--line-strong); }
.micro-buy:disabled { opacity: 0.45; cursor: default; }

.side-stack { display: flex; flex-direction: column; gap: 14px; }
.order-ticket.flashed { box-shadow: 0 0 0 2px var(--accent); }
.side-tabs { display: grid; grid-template-columns: repeat(2, 1fr); gap: 4px; padding: 3px; border-radius: 10px; background: var(--surface); border: 1px solid var(--line); }
.side-tab { padding: 6px 0; border-radius: 7px; font-size: 13px; font-weight: 600; color: var(--muted); background: transparent; }
.side-tab.buy.active { color: #ffffff; background: #10b981; }
.side-tab.sell.active { color: #ffffff; background: #ef4444; }
.mode-row { display: flex; align-items: center; gap: 6px; }
.mode-chip { padding: 3px 9px; border-radius: 7px; font-size: 11.5px; color: var(--muted); background: var(--surface); border: 1px solid transparent; }
.mode-chip.active { color: var(--accent); border-color: var(--line-strong); background: var(--tint); font-weight: 600; }
.ticket-row { display: flex; align-items: center; justify-content: space-between; gap: 10px; font-size: 13px; }
.price-input { width: 132px; padding: 5px 10px; border-radius: 8px; text-align: right; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 13px; font-weight: 600; color: var(--text); background: var(--surface); border: 1px solid var(--line-strong); }
.quick-price-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; }
.qp-btn { display: flex; align-items: center; justify-content: space-between; gap: 4px; padding: 5px 8px; border-radius: 8px; font-size: 11px; color: var(--muted); background: var(--surface); border: 1px solid var(--line); }
.qp-btn.active { color: var(--accent); border-color: var(--accent); background: var(--tint); }
.max-qty-chip { padding: 1px 6px; border-radius: 5px; font-size: 10.5px; font-weight: 600; color: var(--accent); background: var(--tint); border: 1px solid var(--line-strong); }
.ticket-total { font-size: 18px; font-weight: 700; font-variant-numeric: tabular-nums; }
.order-submit { width: 100%; min-height: 38px; border-radius: 10px; font-size: 13.5px; font-weight: 600; color: #ffffff; }
.order-submit.buy { background: #10b981; }
.order-submit.sell { background: #ef4444; }
.order-submit:disabled { opacity: 0.45; cursor: not-allowed; }
.active-orders { padding-top: 8px; border-top: 1px solid var(--line); display: flex; flex-direction: column; gap: 6px; }
.sub-head { font-size: 11px; color: var(--muted); }
.order-item { display: flex; align-items: center; justify-content: space-between; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 11.5px; }
.panel-head { display: flex; align-items: baseline; justify-content: space-between; gap: 8px; }
.panel-head small { font-size: 11.5px; color: var(--muted); }
.alerts-list { display: flex; flex-direction: column; gap: 8px; }
.alert-row { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 8px 10px; border-radius: 9px; background: var(--surface); border: 1px solid var(--line); }
.alert-dir { font-size: 10.5px; color: var(--accent); }
.alert-done { font-size: 10px; padding: 1px 5px; border-radius: 4px; background: var(--tint); color: var(--accent); }
.alert-channels { display: flex; gap: 6px; margin-top: 2px; font-size: 10.5px; color: var(--muted); }
.mini-link { font-size: 11px; color: var(--muted); padding: 2px 6px; border-radius: 6px; background: transparent; }
.mini-link:hover { color: var(--text); background: var(--surface-2); }

@media (max-width: 1040px) {
  .buff-hero-main {
    grid-template-columns: 1fr;
  }
  .buff-hero-cover {
    max-width: 320px;
  }
  .terminal-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 720px) {
  .dual-book-grid {
    grid-template-columns: 1fr;
  }
}
</style>
