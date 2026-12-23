import { computed, ref, watch, type InjectionKey } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore } from '@/stores'
import * as api from '@/api/portalEcosystem'
import type { ModelTokenCard, RewardCardTheme } from '@/api/rewardCards'
import type { DecimalJson, NullableDecimalJson } from '@/utils/rewardCard'
import { cents, money, series as demoSeries, marketTape, usePreviewStore } from '@/mock/store'

export const marketKey: InjectionKey<ReturnType<typeof usePortalMarket>> = Symbol('market')

const VALID_THEMES = new Set<RewardCardTheme>([
  'obsidian-gold',
  'holo-prism',
  'cyber-cyan',
  'emerald-jade',
  'crimson-velvet',
  'royal-sapphire',
  'rose-titanium',
  'titanium-silver',
  'amber-sunset',
  'aurora-nebula',
])

const FALLBACK_THEMES_BY_INDEX: RewardCardTheme[] = [
  'obsidian-gold',
  'cyber-cyan',
  'amber-sunset',
  'holo-prism',
  'emerald-jade',
  'royal-sapphire',
]

export function resolveCardTheme(raw: string | undefined, fallbackIdx = 0): RewardCardTheme {
  if (raw && VALID_THEMES.has(raw as RewardCardTheme)) return raw as RewardCardTheme
  return FALLBACK_THEMES_BY_INDEX[fallbackIdx % FALLBACK_THEMES_BY_INDEX.length] ?? 'obsidian-gold'
}

export function buildMarketHoloCard(input: {
  id: number
  skuIndex: number
  code: string
  title: string
  displayLabel: string
  theme?: string
  cardCode?: string
  totalUnits: number
  usedUnits?: number
  maxCoveredCost?: NullableDecimalJson
  usedCoveredCost?: DecimalJson
  expiresAt?: string | null
  createdAt?: string
}): ModelTokenCard {
  const total = Math.max(0, input.totalUnits || 0)
  const used = Math.max(0, Math.min(total, input.usedUnits || 0))
  return {
    id: input.id,
    user_id: 0,
    title: input.title || input.code,
    display_label: input.displayLabel || input.code,
    card_code: input.cardCode || undefined,
    sku_code: input.code,
    theme: resolveCardTheme(input.theme, input.skuIndex),
    model_patterns: [input.displayLabel || input.code],
    platforms: [],
    priority: 1,
    status: 'listed',
    total_units: total,
    used_units: used,
    reserved_units: 0,
    max_covered_cost: input.maxCoveredCost ?? null,
    used_covered_cost: input.usedCoveredCost ?? 0,
    expires_at: input.expiresAt ?? null,
    created_at: input.createdAt || new Date().toISOString(),
  }
}

export function usePortalMarket() {
  const preview = import.meta.env.VITE_MOCK_API === '1' ? usePreviewStore() : null
  const route = useRoute()
  const { t } = useI18n()
  const app = useAppStore()
  const auth = useAuthStore()
  const busy = ref(false)
  const loading = ref(!preview)
  const inventory = ref<api.MarketSKU[]>([])
  const listings = ref<api.MarketListing[]>([])
  const orders = ref<api.MarketBuyOrder[]>([])
  const alerts = ref<api.PriceAlert[]>([])
  const book = ref<api.OrderbookSnapshot>()
  const period = ref<api.CandlePeriod>('1h')
  const bars = ref<Array<Omit<api.CandleBar, 'time'> & { time: number }>>([])
  const revision = ref(0)
  const balance = computed(() => preview ? preview.user.balance : cents(auth.user?.balance ?? 0))
  const series = computed(() => preview ? demoSeries.map((s, idx) => ({
    ...s,
    theme: resolveCardTheme(undefined, idx),
    maxCoveredCost: null as NullableDecimalJson,
    usedCoveredCost: 0 as DecimalJson,
  })) : inventory.value.map((s, idx) => ({
    code: s.sku_code,
    name: s.title || s.display_label || s.sku_code,
    displayLabel: s.display_label,
    theme: resolveCardTheme(s.theme, idx),
    units: s.total_units,
    floor: 0,
    maxCoveredCost: s.max_covered_cost ?? null,
    usedCoveredCost: s.used_covered_cost ?? 0,
  })))
  const sku = computed(() => {
    const key = String(route.params.sku ?? route.query.sku ?? '')
    if (!preview && key) {
      const index = series.value.findIndex(s => s.code === key)
      if (index >= 0) return index
    }
    return series.value[Number(key)] ? Number(key) : 0
  })
  const code = computed(() => series.value[sku.value]?.code ?? '')
  const resetCard = computed(() => preview ? sku.value === 2 : code.value === 'weekly_reset')
  const pricing = computed(() => book.value?.pricing)
  const listed = computed(() => preview ? preview.listed : listings.value.map(l => ({
    id: l.card_id, sku: series.value.findIndex(s => s.code === l.sku_code), price: l.price_cents,
  })))
  const sealed = computed(() => preview ? preview.sealed : inventory.value.flatMap((s, index) =>
    (s.sealed_card_ids ?? []).map(id => ({ id, sku: index, price: 0 }))))
  const asks = computed(() => preview ? preview.book(sku.value).map(a => ({
    ...a,
    own: Boolean(a.own),
    cardId: a.id,
    title: series.value[sku.value]?.name ?? '',
    displayLabel: series.value[sku.value]?.displayLabel ?? '',
    cardCode: `RC-MK-${String(a.id).padStart(6, '0')}`,
    theme: series.value[sku.value]?.theme ?? 'obsidian-gold',
    totalUnits: series.value[sku.value]?.units ?? 0,
    usedUnits: 0,
     maxCoveredCost: null,
     usedCoveredCost: 0,
    expiresAt: null as string | null,
    createdAt: new Date(preview.now).toISOString(),
  })) : (book.value?.asks ?? []).map(l => ({
    id: l.id,
    cardId: l.card_id,
    sku: sku.value,
    seller: l.seller_name || '#' + l.seller_id,
    price: l.price_cents,
    qty: 1,
    own: l.seller_id === auth.user?.id,
    title: l.title || series.value[sku.value]?.name || l.sku_code,
    displayLabel: l.display_label || series.value[sku.value]?.displayLabel || l.sku_code,
    cardCode: l.card_code || '',
    theme: resolveCardTheme(l.theme || series.value[sku.value]?.theme, sku.value),
    totalUnits: l.total_units || series.value[sku.value]?.units || 0,
    usedUnits: l.used_units || 0,
     maxCoveredCost: l.max_covered_cost,
     usedCoveredCost: l.used_covered_cost,
    expiresAt: l.expires_at ?? null,
    createdAt: l.created_at,
  })))
  const bids = computed(() => preview ? preview.bids(sku.value) : (book.value?.bids ?? []).map(b => ({
    id: b.id, buyer: b.buyer_name || '#' + b.buyer_id, price: b.price_cents, qty: b.qty - b.filled_qty,
    own: b.buyer_id === auth.user?.id,
  })))
  const tape = computed(() => preview ? marketTape(sku.value, preview.now, preview.trades, 96 * 45)
    : (book.value?.trades ?? []).map(r => ({
      time: Date.parse(r.created_at), qty: r.qty, price: r.price_cents, sku: sku.value,
    })).sort((a, b) => a.time - b.time))
  const skuOrders = computed(() => preview ? preview.limitOrders.filter(o => o.sku === sku.value)
    : orders.value.filter(o => o.sku_code === code.value).map(o => ({
      id: o.id, sku: sku.value, price: o.price_cents, side: 'buy' as const,
      qty: o.qty - o.filled_qty, createdAt: Date.parse(o.created_at),
    })))
  const skuAlerts = computed(() => preview ? preview.priceAlerts.filter(a => a.sku === sku.value)
    : alerts.value.filter(a => a.sku_code === code.value).map(a => ({
      id: a.id, sku: sku.value, price: a.target_price_cents, direction: a.direction,
      inApp: a.notify_in_app, email: a.notify_email, triggered: !!a.triggered_at,
      createdAt: Date.parse(a.created_at),
    })))

  function report(error: unknown) {
    app.showError((error as { message?: string })?.message || t('common.error'))
  }

  async function refresh() {
    await Promise.all([
      api.listMyListings().then(data => {
        inventory.value = data.skus ?? []
        listings.value = data.listings ?? []
      }).catch(report),
      api.listMyBuyOrders().then(data => { orders.value = data.orders ?? [] }).catch(report),
      api.listPriceAlerts().then(data => { alerts.value = data.alerts ?? [] }).catch(report),
    ])
    loading.value = false
  }

  if (!preview) {
    void refresh()
    watch([code, revision], async ([key], [previous], onCleanup) => {
      let stale = false
      onCleanup(() => { stale = true })
      if (key !== previous) book.value = undefined
      if (!key) return
      try {
        const snapshot = await api.getOrderbook(key)
        if (!stale) book.value = snapshot
      } catch (error) {
        if (!stale) report(error)
      }
    }, { flush: 'sync' })
    watch([code, period, revision], async ([key, interval], [previous, oldPeriod], onCleanup) => {
      let stale = false
      onCleanup(() => { stale = true })
      if (key !== previous || interval !== oldPeriod) bars.value = []
      if (!key) return
      try {
        const data = await api.getCandles(key, interval, 300)
        if (!stale) bars.value = (data.bars ?? []).map(b => ({ ...b, time: Date.parse(b.time) }))
          .sort((a, b) => a.time - b.time)
      } catch (error) {
        if (!stale) report(error)
      }
    })
  }

  async function mutate(action: () => Promise<unknown>, success = t('portal.updated')) {
    if (busy.value) return false
    busy.value = true
    try {
      const result = await action()
      app.showSuccess(typeof result === 'string' ? result : success)
      await Promise.all([refresh(), auth.refreshUser().catch(report)])
      revision.value++
      return true
    } catch (error) {
      report(error)
      return false
    } finally {
      busy.value = false
    }
  }

  function quote(qty: number) {
    if (preview) return preview.sweep(sku.value, qty, Number.MAX_SAFE_INTEGER)
    const available = asks.value.filter(a => !a.own).slice(0, qty)
    const total = available.reduce((n, a) => n + a.price, 0)
    const error = !Number.isInteger(qty) || qty < 1 || available.length < qty
      ? 'outOfStock' : total > balance.value ? 'noFunds' : ''
    return { total, error }
  }

  async function buy(qty: number, offer?: { id: number; price: number }) {
    if (preview) {
      const result = preview.sweep(sku.value, qty, offer?.price ?? Number.MAX_SAFE_INTEGER, true, offer?.id)
      preview.notify(result.error ? t('portal.' + result.error) : t('portal.bought', { amount: money(result.total) }))
      return !result.error
    }
    const maxPrice = offer?.price ?? asks.value.filter(a => !a.own)[qty - 1]?.price
    if (!maxPrice || (!offer && quote(qty).error)) return false
    return mutate(async () => {
      const result = await api.buyListings({
        sku_code: code.value, qty, max_price_cents: maxPrice, listing_id: offer?.id,
      })
      return t('portal.bought', { amount: money(result.total_cents) })
    })
  }

  function submitLimit(side: 'buy' | 'sell', price: number, qty: number) {
    if (!Number.isSafeInteger(qty) || qty < 1 || !Number.isSafeInteger(price) || price < 1) {
      app.showError(t('portal.invalidPrice'))
      return false
    }
    const sku_code = code.value
    if (side === 'buy') return mutate(() => api.createBuyOrder({ sku_code, price_cents: price, qty }))
    const cards = sealed.value.filter(c => c.sku === sku.value).slice(0, qty)
    if (cards.length !== qty) {
      app.showError(t('portal.noCards'))
      return false
    }
    const low = price < (pricing.value?.low_price_guard_cents ?? 0)
    if (low && !window.confirm('卖价低于市场保护价，确认上架？')) return false
    return mutate(() => api.batchListCards({
      items: cards.map(c => ({ card_id: c.id, sku_code, price_cents: price })),
      confirm_low_price: low,
    }))
  }

  function addAlert(a: { price: number; direction: 'above' | 'below'; inApp: boolean; email: boolean }) {
    if (preview) return preview.addPriceAlert(sku.value, a.price, a.direction, a.inApp, a.email)
    return mutate(() => api.createPriceAlert({
      sku_code: code.value, target_price_cents: a.price, direction: a.direction,
      notify_in_app: a.inApp, notify_email: a.email,
    }))
  }

  function removeAlert(id: number) {
    if (preview) return preview.removePriceAlert(id)
    return mutate(() => api.deletePriceAlert(id))
  }

  function cancelOrder(id: number) {
    if (preview) return preview.cancelLimitOrder(id)
    return mutate(() => api.cancelBuyOrder(id))
  }

  return { preview, series, sku, code, resetCard, balance, loading, busy, listings, listed, sealed,
    asks, bids, pricing, tape, bars, period, skuOrders, skuAlerts, quote, buy, submitLimit,
    addAlert, removeAlert, cancelOrder, mutate, report }
}
