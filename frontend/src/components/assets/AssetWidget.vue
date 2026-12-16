<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePreviewStore, money, sum, number, series } from '@/mock/store'
import { marketStats } from '@/components/portal/marketStats'
import Icon from '@/components/icons/Icon.vue'
defineProps<{ kind: string; expanded?: boolean }>()
const { t } = useI18n()
const p = usePreviewStore()
const income = computed(() =>
  sum(
    p.shares.filter((s) => new Date(s.time).toDateString() === new Date(p.now).toDateString()),
    (s) => s.amount - s.refunded,
  ),
)
const prices = computed(() =>
  series.map((s, i) => {
    const floor = p.book(i)[0]?.price
    const { tape, change } = marketStats(i, p.now, p.trades)
    const data = tape.map((r) => r.price)
    const low = Math.min(...data)
    const range = Math.max(...data) - low || 1
    const points = data.map((v, j) => [j * 88 / Math.max(1, data.length - 1), 21 - 19 * (v - low) / range])
      .map(([x, y], j, all) => {
        if (!j) return `M${x} ${y}`
        const [px, py] = all[j - 1]
        return `Q${px} ${py} ${(x + px) / 2} ${(y + py) / 2}` + (j === all.length - 1 ? `L${x} ${y}` : '')
      }).join(' ')
    return { floor, points, change, name: s.name, code: s.code }
  }),
)
</script>
<template>
  <div class="asset-ui h-full">
    <div v-if="kind === 'wallet'" class="wallet asset h-full">
      <button class="line w-full" @click="p.dialog = 'ledger'">
        {{ t('assets.ledger') }} <span>↗</span>
      </button>
      <strong>{{ money(p.user.balance) }}</strong>
      <div class="line flex-wrap">
        <small
          >{{ t('assets.paid') }} · {{ t('assets.bonus') }} {{ money(p.user.bonus_balance) }}</small
        >
        <button @click="p.dialog = 'pack'">{{ t('assets.pack') }} →</button>
      </div>
    </div>
    <RouterLink v-else-if="kind === 'cards'" to="/reward-cards" class="asset h-full">
      <span class="line"
        >{{ t('assets.cards') }}
        <b class="tag">{{ p.active.length }} · {{ t('common.active') }}</b></span
      >
      <strong>{{ number(sum(p.active, (c) => c.left)) }} eToken</strong>
      <small>{{ t('rewardCards.etoken.shortHint') }}</small>
      <div class="flex gap-1" aria-hidden="true">
        <i
          v-for="c in p.active"
          :key="c.id"
          class="h-2 rounded"
          :data-sku="c.sku"
          :style="{ flex: c.left, background: 'var(--series)' }"
        />
      </div>
    </RouterLink>
    <div v-else-if="kind === 'market'" class="surface h-full">
      <RouterLink class="line mb-3" :to="expanded ? '/market' : '/console/market'">
        <h3>{{ t(expanded ? 'portal.markets' : 'assets.market') }} · {{ t('assets.floor') }}<span v-if="expanded"> · 24h</span></h3>
        <Icon name="arrowRight" size="sm" />
      </RouterLink>
      <div :class="expanded ? 'price-grid' : 'price-list'">
        <RouterLink v-for="(r, i) in prices" :key="r.code" :data-sku="i" :to="expanded ? '/market/' + i : '/console/market?sku=' + i">
          <span class="series-name">{{ expanded ? r.name : r.code }}</span>
          <svg viewBox="0 0 88 24" preserveAspectRatio="none" aria-hidden="true">
            <path
              :d="r.points"
              fill="none"
              stroke="var(--series)"
              stroke-width="1.6"
              stroke-linejoin="round"
              vector-effect="non-scaling-stroke"
            />
          </svg>
          <b>{{ r.floor ? money(r.floor) : '—' }}</b>
          <span v-if="expanded" class="change" :class="{ down: r.change < 0 }"
            >{{ r.change >= 0 ? '+' : '' }}{{ r.change.toFixed(2) }}%</span
          >
        </RouterLink>
      </div>
    </div>
    <RouterLink v-else to="/community-pool" class="asset h-full">
      <span class="line"
        >{{ t('assets.pool') }} · {{ t('assets.today') }} <b class="tag">20%</b></span
      >
      <strong>{{ money(income) }}</strong>
      <small
        >T+7 · {{ money(p.frozen) }} / {{ t('assets.pool') }} ·
        {{ p.nodeList.filter((n) => n.online).length }} online</small
      >
    </RouterLink>
  </div>
</template>
