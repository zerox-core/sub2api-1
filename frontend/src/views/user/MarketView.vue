<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { marketKey, usePortalMarket } from '@/composables/usePortalMarket'
import { computed, provide, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PortalShell from '@/components/portal/PortalShell.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import ManageListings from '@/components/portal/ManageListings.vue'
import CandleChart from '@/components/portal/CandleChart.vue'
import ETokenGuide from '@/components/rewards/ETokenGuide.vue'
import Icon from '@/components/icons/Icon.vue'
import { marketStats } from '@/components/portal/marketStats'
import { money, number, sum } from '@/mock/store'
const { t } = useI18n()
const market = usePortalMarket()
provide(marketKey, market)
const { preview, sku, code, series, asks, listed, balance, resetCard, tape: fullTape,
  bars, period, pricing, skuAlerts, skuOrders, loading, busy } = market
const route = useRoute()
const router = useRouter()
const inConsole = computed(() => Boolean(route.meta.consoleShell))
const shellComponent = computed(() => (inConsole.value ? AppLayout : PortalShell))
const managing = ref(false)
const qty = ref(1)
const search = ref('')
const order = ref(1)
watch(
  () => route.fullPath,
  () => {
    qty.value = 1
    search.value = ''
  },
)
const floor = computed(() => asks.value[0]?.price)
const focus = computed(() => Number(route.query.listing))
const matches = computed(() =>
  asks.value
    .filter((a) =>
      [series.value[a.sku]?.name ?? '', series.value[a.sku]?.code ?? '', a.seller, '#' + a.id]
        .join(' ')
        .toLowerCase()
        .includes(search.value.trim().toLowerCase()),
    )
    .sort((a, b) => order.value * (a.price - b.price)),
)
const stats = computed(() => preview ? marketStats(sku.value, preview.now, preview.trades)
  : { change: pricing.value?.change_24h_pct ?? 0, tape: fullTape.value })

function onQuickOrder(payload: { side: 'buy' | 'sell'; price: number }) {
  if (!preview) {
    void market.submitLimit(payload.side, payload.price, 1)
    return
  }
  const res = preview.placeLimitOrder(sku.value, payload.side, payload.price, 1)
  if (!res.error) {
    preview.notify(`已从 K 线提交${payload.side === 'buy' ? '限价买单' : '限价卖单'} ${money(payload.price)}`)
  } else {
    void router.push(`/market/${sku.value}`)
  }
}

const average = computed(() => !preview ? pricing.value?.vwap_24h_cents ?? 0 :
  Math.round(sum(stats.value.tape, (r) => r.price * r.qty) / sum(stats.value.tape, (r) => r.qty)),
)
function step(delta: number) {
  qty.value = Math.max(1, Math.trunc(Number(qty.value)) + delta)
}
const quote = computed(() => market.quote(qty.value))
async function buy(offer?: { id: number; price: number }) {
  if (await market.buy(offer ? 1 : qty.value, offer)) qty.value = 1
}
</script>
<template>
  <component :is="shellComponent">
    <p v-if="!series.length">{{ t(loading ? 'common.loading' : 'assets.empty') }}</p>
    <div v-else :class="inConsole ? 'asset-ui stack' : 'stack'">
    <div class="line page-heading">
      <div>
        <h1>{{ t('assets.market') }}</h1>
        <p>{{ t('portal.marketInfo') }}</p>
      </div>
      <button class="primary" @click="managing = true">
        <Icon name="plus" size="sm" />{{ t('portal.sell') }} · {{ listed.length }}
      </button>
    </div>
    <nav class="series-nav">
      <RouterLink
        v-for="(s, i) in series"
        :key="s.code"
        :to="{ path: route.path, query: { sku: preview ? i : s.code } }"
        class="series-name"
        :data-sku="i"
        :aria-current="i === sku ? 'page' : undefined"
        >{{ s.name }}</RouterLink
      >
    </nav>
    <div class="portal-split">
      <section class="surface stock-chart" :data-sku="sku">
        <div class="market-stats">
          <div>
            <small>{{ t('assets.floor') }}</small>
            <div class="flex flex-wrap items-center gap-3">
              <strong>{{ floor ? money(floor) : '—' }}</strong>
              <span class="change" :class="{ down: stats.change < 0 }"
                >24h {{ stats.change >= 0 ? '+' : '' }}{{ stats.change.toFixed(2) }}%</span
              >
            </div>
          </div>
          <div>
            <small>{{ t('portal.avg') }}</small
            ><b>{{ money(average) }}</b>
          </div>
          <div>
            <small>{{ t('portal.stock') }}</small
            ><b>{{ sum(asks, (a) => a.qty) }}</b>
          </div>
          <RouterLink
            class="secondary ml-auto self-center !min-h-[32px] !px-3 !py-1 !text-xs"
            :to="'/market/' + (preview ? sku : encodeURIComponent(code))"
          >
            独立盘面 ↗
          </RouterLink>
        </div>
        <CandleChart
          :tape="fullTape"
          :bars="preview ? undefined : bars"
          @update:period="period = $event"
          :alerts="skuAlerts"
          :orders="skuOrders"
          compact
          @quick-order="onQuickOrder"
          @add-alert="market.addAlert"
          @remove-alert="market.removeAlert"
        />
        <div class="line">
          <small>K 线蜡烛图 · 支持 MA / BOLL / VOL / MACD / RSI</small
          ><small>{{ series[sku].code }}</small>
        </div>
      </section>
      <form class="surface sweep" @submit.prevent="buy()">
        <div class="line">
          <h3>{{ t('portal.sweep') }}</h3>
          <small>{{ t('assets.paid') }} {{ money(balance) }}</small>
        </div>
        <div class="line">
          <label for="sweep-qty">{{ t('portal.qty') }}</label>
          <div class="stepper">
            <button
              type="button"
              :aria-label="t('portal.decrease')"
              :disabled="qty <= 1"
              @click="step(-1)"
            >
              −
            </button>
            <input id="sweep-qty" v-model.number="qty" type="number" min="1" required />
            <button type="button" :aria-label="t('portal.increase')" @click="step(1)">
              <Icon name="plus" size="sm" />
            </button>
          </div>
        </div>
        <div class="line">
          {{ t('portal.estimate')
          }}<strong aria-live="polite">{{
            quote.error && quote.error !== 'noFunds' ? '—' : money(quote.total)
          }}</strong>
        </div>
        <button class="primary" type="submit" :disabled="busy || !!quote.error">
          {{ quote.error ? t('portal.' + quote.error) : t('portal.pay') }}
        </button>
        <small>{{ t('portal.paidOnly') }}</small>
      </form>
    </div>
    <div class="shelf-filter">
      <h2>{{ t('portal.shelf') }}</h2>
      <input
        v-model="search"
        type="search"
        :aria-label="t('portal.search')"
        :placeholder="t('portal.search')"
      />
      <select v-model="order" :aria-label="t('portal.sort')">
        <option :value="1">{{ t('portal.asc') }}</option>
        <option :value="-1">{{ t('portal.desc') }}</option>
      </select>
    </div>
    <p v-if="focus && !asks.some((a) => a.id === focus)">{{ t('portal.unavailable') }}</p>
    <div class="shelf">
      <article
        v-for="a in matches"
        :key="a.id"
        class="ticket"
        :data-sku="sku"
        :class="{ chosen: a.id === focus }"
      >
        <div class="line">
          <b class="series-name">{{ series[sku].name }}</b
          ><span class="ticket-provider">{{ series[sku].displayLabel }}</span>
        </div>
        <div>
          <strong class="flex items-baseline gap-1.5"
            >{{ resetCard ? t('portal.resetValue') : number(series[sku].units) }}
            <span v-if="!resetCard">eToken</span><ETokenGuide v-if="!resetCard"
          /></strong>
          <small>{{ t(resetCard ? 'portal.resetValid' : 'portal.valid') }}</small>
        </div>
        <div class="line">
          <span class="flex items-center gap-2"><Icon name="user" size="sm" />{{ a.seller }}</span
          ><small>{{ t('portal.stock') }} · {{ a.qty }}</small>
        </div>
        <div class="line ticket-buy">
          <h2>{{ money(a.price) }}</h2>
          <button class="primary" :disabled="busy || !!a.own" @click="buy(a)">
            {{ t(a.own ? 'portal.own' : 'portal.buy') }}
          </button>
        </div>
      </article>
    </div>
    <p v-if="!matches.length">{{ t('assets.empty') }}</p>
    <ManageListings v-if="managing" @close="managing = false" />
    </div>
  </component>
</template>
