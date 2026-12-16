<script setup lang="ts">
import { computed, provide, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { money, cents, number, stamp, sum, day } from '@/mock/store'
import { useAppStore } from '@/stores'
import { marketKey, usePortalMarket } from '@/composables/usePortalMarket'
import PortalShell from '@/components/portal/PortalShell.vue'
import CandleChart from '@/components/portal/CandleChart.vue'
import ManageListings from '@/components/portal/ManageListings.vue'
import ETokenGuide from '@/components/rewards/ETokenGuide.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const market = usePortalMarket()
provide(marketKey, market)
const { preview, series, sku, code, asks, bids: bidList, listed, sealed, balance, resetCard,
  tape: fullTape, bars, period, pricing, skuAlerts, skuOrders, loading, busy } = market
const app = useAppStore()
const router = useRouter()
const currentSeries = computed(() => series.value[sku.value])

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

// Dual Orderbook (Bid 1..6 + Ask 1..6) below the K-Line chart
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

// Recent 12 trades for live tape
const recentTrades = computed(() => {
  const list = fullTape.value.slice(-13)
  const out: { time: number; price: number; qty: number; up: boolean }[] = []
  for (let i = list.length - 1; i >= (preview ? 1 : 0) && out.length < 12; i--) {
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

function fillFromOrderbook(side: 'buy' | 'sell', price: number) {
  tradeSide.value = side
  orderType.value = 'limit'
  limitPriceDollar.value = (price / 100).toFixed(2)
  flashTicket()
}

// One-click smart pricing presets (一键定价)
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

// K-Line Right-Click Handlers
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
</script>

<template>
  <PortalShell>
    <p v-if="!currentSeries">{{ t(loading ? 'common.loading' : 'assets.empty') }}</p>
    <div v-else class="terminal-page">
      <!-- Top Breadcrumb + Quick SKU Switcher + Color Convention Toggle -->
      <header class="terminal-topbar">
        <div class="topbar-left">
          <RouterLink class="back-btn" :to="{ path: '/market', query: { sku: preview ? sku : code } }">
            <Icon name="arrowLeft" size="sm" />交易市场
          </RouterLink>

          <nav class="sku-switcher" aria-label="切换卡种盘面">
            <button
              v-for="(s, i) in series"
              :key="s.code"
              type="button"
              class="sku-tab"
              :class="{ active: i === sku }"
              :data-sku="i"
              @click="selectSku(i)"
            >
              <span class="sku-dot" />
              <span>{{ s.name }}</span>
            </button>
          </nav>
        </div>

        <div class="topbar-right">
          <button
            type="button"
            class="color-toggle"
            title="切换涨跌配色习惯"
            @click="toggleColorMode"
          >
            <span class="dot-pair">
              <i :style="{ background: upColor }" />
              <i :style="{ background: downColor }" />
            </span>
            {{ cnColor ? '红涨绿跌' : '绿涨红跌' }}
          </button>
          <button type="button" class="primary sell-btn" @click="managing = true">
            <Icon name="plus" size="sm" />{{ t('portal.sell') }} · {{ listed.length }}
          </button>
        </div>
      </header>

      <!-- Stock-Terminal Quote Header Strip -->
      <section class="surface quote-banner" :data-sku="sku">
        <div class="quote-identity">
          <div class="flex flex-wrap items-center gap-2.5">
            <h1 class="quote-name">{{ currentSeries.name }}</h1>
            <span class="quote-code">{{ currentSeries.code }}</span>
            <span class="quote-spec">
              <template v-if="resetCard">7日消费重置卡</template>
              <template v-else>{{ number(currentSeries.units) }} eToken</template>
            </span>
          </div>

          <div class="quote-price-row">
            <strong
              class="quote-price"
              :style="{ color: quoteStats.diff >= 0 ? upColor : downColor }"
            >
              {{ money(floor) }}
            </strong>
            <span
              class="quote-delta"
              :style="{
                color: quoteStats.diff >= 0 ? upColor : downColor,
                background: (quoteStats.diff >= 0 ? upColor : downColor) + '1a',
              }"
            >
              {{ quoteStats.diff >= 0 ? '+' : '' }}{{ money(quoteStats.diff) }}
              ({{ quoteStats.pct >= 0 ? '+' : '' }}{{ quoteStats.pct.toFixed(2) }}%)
            </span>
            <span class="quote-provider">{{ currentSeries.displayLabel }}</span>
          </div>
        </div>

        <div class="quote-metrics">
          <div class="qm-item">
            <small>24h 最高</small>
            <b>{{ money(quoteStats.high) }}</b>
          </div>
          <div class="qm-item">
            <small>24h 最低</small>
            <b>{{ money(quoteStats.low) }}</b>
          </div>
          <div class="qm-item">
            <small>24h 均价</small>
            <b>{{ money(quoteStats.avg) }}</b>
          </div>
          <div class="qm-item">
            <small>24h 成交量</small>
            <b>{{ quoteStats.vol }} 张</b>
          </div>
          <div class="qm-item">
            <small>当前在售</small>
            <b>{{ totalStock }} 张</b>
          </div>
        </div>
      </section>

      <!-- Main Stock Terminal Split: Left (K-Line + Dual Bid/Ask Orderbook) | Right (Order Ticket + Alerts + Trades) -->
      <div class="terminal-grid">
        <div class="main-col">
          <!-- Interactive Candlestick K-Line -->
          <section class="surface chart-panel">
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

          <!-- Dual Buy & Sell Orderbook Below K-Line (买卖双边盘口) -->
          <section class="surface dual-book-panel">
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
              <!-- Left: Buy / Bid Book (买盘五档) -->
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

              <!-- Right: Sell / Ask Book (卖盘五档) -->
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

        <!-- Right Side Panel: Dual Buy/Sell Order Ticket + Price Alerts + Recent Trades -->
        <aside class="side-stack">
          <!-- Buy / Sell Order Ticket -->
          <form
            class="surface order-ticket"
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
                <template v-if="tradeSide === 'buy'">
                  余额 {{ money(balance) }}
                </template>
                <template v-else>
                  可卖封存 {{ sealedOfSku.length }} 张
                </template>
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
                <template v-else>
                  {{ money(limitTotal) }}
                </template>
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
              <template v-else-if="tradeSide === 'buy'">
                提交限价买单
              </template>
              <template v-else>
                {{ sealedOfSku.length < qty ? '封存库存不足' : '提交限价卖单' }}
              </template>
            </button>

            <!-- Active Limit Orders -->
            <div v-if="skuOrders.length" class="active-orders">
              <div class="sub-head">
                <span>当前委托 ({{ skuOrders.length }})</span>
              </div>
              <div v-for="ord in skuOrders" :key="ord.id" class="order-item">
                <span :style="{ color: ord.side === 'buy' ? upColor : downColor }">
                  {{ ord.side === 'buy' ? '买' : '卖' }} {{ money(ord.price) }} × {{ ord.qty }}
                </span>
                <button
                  type="button"
                  class="mini-link"
                  @click="market.cancelOrder(ord.id)"
                >
                  撤单
                </button>
              </div>
            </div>
          </form>

          <!-- Price Alerts Panel (K-Line Markers + In-App & Email Notifications) -->
          <section class="surface alerts-panel">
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
                    <span class="alert-dir">
                      {{ al.direction === 'above' ? '涨破' : '跌破' }}
                    </span>
                    <span v-if="al.triggered" class="alert-done">已触发</span>
                  </div>
                  <div class="alert-channels">
                    <span v-if="al.inApp">平台内</span>
                    <span v-if="al.email">邮箱</span>
                  </div>
                </div>
                <div class="flex items-center gap-1.5">
                  <button
                    type="button"
                    v-if="preview"
                    class="mini-link accent"
                    title="模拟价格触及该线，测试平台内+邮箱通知"
                    @click="preview.triggerPriceAlert(al.id)"
                  >
                    测试触发
                  </button>
                  <button
                    type="button"
                    class="mini-link"
                    aria-label="删除预警"
                    @click="market.removeAlert(al.id)"
                  >
                    删除
                  </button>
                </div>
              </div>
            </div>
            <p v-else class="text-xs text-[var(--muted)]">
              在 K 线图任意价位点击鼠标右键，即可添加价格预警线并选择平台内或邮箱通知。
            </p>
          </section>

          <!-- Recent Trades Tape (逐笔成交) -->
          <section class="surface tape-panel">
            <div class="panel-head">
              <h3>最近成交</h3>
              <small>逐笔记录</small>
            </div>
            <div class="tape-list">
              <div
                v-for="(tr, idx) in recentTrades.slice(0, 8)"
                :key="tr.time + '-' + idx"
                class="tape-row"
              >
                <span class="tape-time">{{ stamp(tr.time).slice(6, 14) }}</span>
                <b :style="{ color: tr.up ? upColor : downColor }">{{ money(tr.price) }}</b>
                <span class="tape-qty">{{ tr.qty }} 张</span>
              </div>
            </div>
          </section>
        </aside>
      </div>

      <!-- Bottom Full Listings Shelf for This SKU -->
      <section class="sku-shelf-section">
        <div class="shelf-head">
          <h2>{{ currentSeries.name }} · 全部在售挂单</h2>
          <small>共 {{ asks.length }} 笔挂单 · {{ totalStock }} 张库存</small>
        </div>

        <div class="shelf">
          <article v-for="a in asks" :key="a.id" class="ticket" :data-sku="sku">
            <div class="line">
              <b class="series-name">{{ currentSeries.name }}</b>
              <span class="ticket-provider">{{ currentSeries.displayLabel }}</span>
            </div>
            <div>
              <strong class="flex items-baseline gap-1.5">
                {{ resetCard ? t('portal.resetValue') : number(currentSeries.units) }}
                <span v-if="!resetCard">eToken</span>
                <ETokenGuide v-if="!resetCard" />
              </strong>
              <small>{{ t(resetCard ? 'portal.resetValid' : 'portal.valid') }}</small>
            </div>
            <div class="line">
              <span class="flex items-center gap-2"><Icon name="user" size="sm" />{{ a.seller }}</span>
              <small>{{ t('portal.stock') }} · {{ a.qty }}</small>
            </div>
            <div class="line ticket-buy">
              <h2>{{ money(a.price) }}</h2>
              <button class="primary" :disabled="busy || !!a.own" @click="quickBuyAsk(a)">
                {{ t(a.own ? 'portal.own' : 'portal.buy') }}
              </button>
            </div>
          </article>
        </div>
      </section>

      <ManageListings v-if="managing" @close="managing = false" />
    </div>
  </PortalShell>
</template>

<style scoped>
.terminal-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.terminal-topbar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.topbar-left,
.topbar-right {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.back-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 10px;
  font-size: 13px;
  font-weight: 500;
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--line);
  transition: border-color 0.18s ease, color 0.18s ease;
}

.back-btn:hover {
  border-color: var(--line-strong);
  color: var(--accent);
}

.sku-switcher {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px;
  padding: 3px;
  border-radius: 11px;
  background: var(--surface);
  border: 1px solid var(--line);
}

.sku-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 11px;
  border-radius: 8px;
  font-size: 12.5px;
  font-weight: 500;
  color: var(--muted);
  background: transparent;
  transition: background 0.16s ease, color 0.16s ease;
}

.sku-tab:hover {
  color: var(--text);
}

.sku-tab.active {
  color: var(--text);
  background: var(--surface-2);
  font-weight: 600;
}

.sku-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--series, var(--accent));
}

.color-toggle {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 6px 11px;
  border-radius: 10px;
  font-size: 12px;
  color: var(--muted);
  background: var(--surface);
  border: 1px solid var(--line);
  transition: color 0.16s ease, border-color 0.16s ease;
}

.color-toggle:hover {
  color: var(--text);
  border-color: var(--line-strong);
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

.sell-btn {
  min-height: 34px;
  padding: 6px 14px;
  font-size: 13px;
}

/* Quote Banner */
.quote-banner {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 18px 22px;
}

.quote-identity {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.quote-name {
  font-size: 22px;
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.15;
}

.quote-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: 6px;
  color: var(--muted);
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.quote-spec {
  font-size: 11.5px;
  color: var(--accent);
}

.quote-price-row {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 10px;
}

.quote-price {
  font-size: 32px;
  font-weight: 700;
  letter-spacing: -0.03em;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.quote-delta {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12.5px;
  font-weight: 600;
  padding: 3px 9px;
  border-radius: 7px;
  font-variant-numeric: tabular-nums;
}

.quote-provider {
  font-size: 12px;
  color: var(--muted);
}

.quote-metrics {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 18px 26px;
}

.qm-item {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.qm-item small {
  font-size: 11px;
  color: var(--muted);
}

.qm-item b {
  font-size: 14.5px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

/* Main Terminal Split */
.terminal-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 336px;
  gap: 16px;
  align-items: start;
}

.main-col {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
}

.chart-panel {
  padding: 16px 18px;
}

/* Dual Buy / Sell Orderbook Below K-Line */
.dual-book-panel {
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.dual-book-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.dual-book-head h3 {
  font-size: 14.5px;
  font-weight: 600;
}

.spread-pill {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  padding: 2px 8px;
  border-radius: 6px;
  color: var(--muted);
  background: var(--surface-2);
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
  transition: width 0.25s ease;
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
  transition: background 0.14s ease;
}

.book-row:hover {
  background: var(--surface-2);
}

.depth-bar {
  position: absolute;
  top: 0;
  bottom: 0;
  pointer-events: none;
  border-radius: 6px;
}

.depth-bar.left-bar {
  right: 0;
}

.depth-bar.right-bar {
  left: 0;
}

.cell {
  position: relative;
  z-index: 1;
}

.rank-cell,
.price-cell {
  display: flex;
  align-items: center;
  gap: 6px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}

.rank-tag {
  font-size: 10.5px;
  color: var(--muted);
}

.own-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--accent);
}

.peer-cell {
  color: var(--muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.right-cell {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-variant-numeric: tabular-nums;
}

.qty-num {
  color: var(--text);
}

.micro-buy {
  padding: 2px 8px;
  border-radius: 6px;
  font-size: 11px;
  font-weight: 600;
  color: var(--accent);
  background: var(--tint);
  border: 1px solid var(--line-strong);
}

.micro-buy:disabled {
  opacity: 0.45;
  cursor: default;
}

/* Right Side Stack */
.side-stack {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.order-ticket,
.alerts-panel,
.tape-panel {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.order-ticket.flashed {
  box-shadow: 0 0 0 2px var(--accent);
  transition: box-shadow 0.25s ease;
}

.side-tabs {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 4px;
  padding: 3px;
  border-radius: 10px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.side-tab {
  padding: 6px 0;
  border-radius: 7px;
  font-size: 13px;
  font-weight: 600;
  color: var(--muted);
  background: transparent;
  transition: background 0.16s ease, color 0.16s ease;
}

.side-tab.buy.active {
  color: #ffffff;
  background: #10b981;
}

.side-tab.sell.active {
  color: #ffffff;
  background: #ef4444;
}

.mode-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.mode-chip {
  padding: 3px 9px;
  border-radius: 7px;
  font-size: 11.5px;
  color: var(--muted);
  background: var(--surface-2);
  border: 1px solid transparent;
}

.mode-chip.active {
  color: var(--accent);
  border-color: var(--line-strong);
  background: var(--tint);
  font-weight: 600;
}

.ticket-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  font-size: 13px;
}

.ticket-row label {
  white-space: nowrap;
  flex: none;
}

.price-input {
  width: 132px;
  flex: none;
  padding: 5px 10px;
  border-radius: 8px;
  text-align: right;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
  background: var(--surface-2);
  border: 1px solid var(--line-strong);
}

.quick-price-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px;
}

.qp-btn {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 4px;
  padding: 5px 8px;
  border-radius: 8px;
  font-size: 11px;
  color: var(--muted);
  background: var(--surface-2);
  border: 1px solid var(--line);
  transition: border-color 0.15s ease, color 0.15s ease, background 0.15s ease;
}

.qp-btn:hover {
  color: var(--text);
  border-color: var(--line-strong);
}

.qp-btn.active {
  color: var(--accent);
  border-color: var(--accent);
  background: var(--tint);
}

.qp-btn b {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.max-qty-chip {
  padding: 1px 6px;
  border-radius: 5px;
  font-size: 10.5px;
  font-weight: 600;
  color: var(--accent);
  background: var(--tint);
  border: 1px solid var(--line-strong);
}

.ticket-total {
  font-size: 18px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.order-submit {
  width: 100%;
  min-height: 38px;
  border-radius: 10px;
  font-size: 13.5px;
  font-weight: 600;
  color: #ffffff;
  transition: filter 0.16s ease;
}

.order-submit.buy {
  background: #10b981;
}

.order-submit.sell {
  background: #ef4444;
}

.order-submit:hover:not(:disabled) {
  filter: brightness(1.08);
}

.order-submit:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.active-orders {
  padding-top: 8px;
  border-top: 1px solid var(--line);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.sub-head {
  font-size: 11px;
  color: var(--muted);
}

.order-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11.5px;
}

/* Alerts Panel */
.panel-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.panel-head h3 {
  font-size: 14px;
  font-weight: 600;
}

.panel-head small {
  font-size: 11.5px;
  color: var(--muted);
}

.alerts-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.alert-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 9px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.alert-row.triggered {
  border-color: var(--accent);
}

.alert-dir {
  font-size: 10.5px;
  color: var(--accent);
}

.alert-done {
  font-size: 10px;
  padding: 1px 5px;
  border-radius: 4px;
  background: var(--tint);
  color: var(--accent);
}

.alert-channels {
  display: flex;
  gap: 6px;
  margin-top: 2px;
  font-size: 10.5px;
  color: var(--muted);
}

.mini-link {
  font-size: 11px;
  color: var(--muted);
  padding: 2px 6px;
  border-radius: 6px;
  background: transparent;
  transition: color 0.14s ease, background 0.14s ease;
}

.mini-link:hover {
  color: var(--text);
  background: var(--surface);
}

.mini-link.accent {
  color: var(--accent);
}

/* Recent Trades Tape */
.tape-list {
  display: flex;
  flex-direction: column;
  gap: 5px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
}

.tape-row {
  display: grid;
  grid-template-columns: 1fr 1fr 0.7fr;
  align-items: center;
  padding: 2px 4px;
}

.tape-time {
  color: var(--muted);
}

.tape-qty {
  text-align: right;
  color: var(--muted);
}

/* Bottom Shelf */
.sku-shelf-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-top: 4px;
}

.shelf-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.shelf-head h2 {
  font-size: 16px;
  font-weight: 600;
}

.shelf-head small {
  font-size: 12px;
  color: var(--muted);
}

@media (max-width: 1040px) {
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
