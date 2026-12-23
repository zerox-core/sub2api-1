<script setup lang="ts">
import { computed, provide, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { marketKey, usePortalMarket, buildMarketHoloCard } from '@/composables/usePortalMarket'
import * as api from '@/api/portalEcosystem'
import PortalShell from '@/components/portal/PortalShell.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import ManageListings from '@/components/portal/ManageListings.vue'
import MarketBroadcastBar from '@/components/portal/MarketBroadcastBar.vue'
import CardProvenanceModal from '@/components/portal/CardProvenanceModal.vue'
import GachaDrawerModal from '@/components/portal/GachaDrawerModal.vue'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import { MATERIAL_PACKS } from '@/components/rewards/cardPatterns'
import Icon from '@/components/icons/Icon.vue'
import { money, number } from '@/mock/store'

const { t } = useI18n()
const market = usePortalMarket()
provide(marketKey, market)
const { preview, series, listed, loading } = market
const route = useRoute()
const router = useRouter()
const inConsole = computed(() => Boolean(route.meta.consoleShell))
const shellComponent = computed(() => (inConsole.value ? AppLayout : PortalShell))
const managing = ref(false)
const gachaOpen = ref(route.query.gacha === '1')
const provenanceOpen = ref(false)
const provenanceCode = ref('')
const broadcastBarRef = ref<InstanceType<typeof MarketBroadcastBar> | null>(null)
const search = ref('')
const boardTab = ref<'hot' | 'gainers' | 'floor'>('hot')

function openProvenance(code: string) {
  provenanceCode.value = code
  provenanceOpen.value = true
}

function onGachaDrawn() {
  void broadcastBarRef.value?.reload()
  void loadAllSnapshots()
}

function onGachaGoSell(skuCode: string) {
  gachaOpen.value = false
  router.push(`/market/${encodeURIComponent(skuCode)}`)
}

interface SkuSnapshot {
  stock: number
  floor: number
  avg24h: number
  vol24h: number
  turnover24h: number
  changePct: number
  topCard?: api.MarketListing
}

const snapshots = ref<Record<string, SkuSnapshot>>({})

async function loadAllSnapshots() {
  if (preview || !series.value.length) return
  const entries = await Promise.all(
    series.value.map(async (s) => {
      try {
        const snap = await api.getOrderbook(s.code)
        const p = snap.pricing
        const asks = snap.asks ?? []
        const floor = p?.floor_cents || asks[0]?.price_cents || 0
        const vol = p?.volume_24h || 0
        const avg = p?.vwap_24h_cents || floor
        return [
          s.code,
          {
            stock: asks.length,
            floor,
            avg24h: avg,
            vol24h: vol,
            turnover24h: vol * avg,
            changePct: p?.change_24h_pct ?? 0,
            topCard: asks[0],
          } satisfies SkuSnapshot,
        ] as const
      } catch {
        return [
          s.code,
          { stock: 0, floor: 0, avg24h: 0, vol24h: 0, turnover24h: 0, changePct: 0 } satisfies SkuSnapshot,
        ] as const
      }
    }),
  )
  const map: Record<string, SkuSnapshot> = {}
  for (const [k, v] of entries) map[k] = v
  snapshots.value = map
}

watch(
  () => series.value.map((s) => s.code).join(','),
  () => {
    void loadAllSnapshots()
  },
  { immediate: true },
)

const skuCards = computed(() =>
  series.value.map((s, idx) => {
    const snap = snapshots.value[s.code]
    const demoFloor = preview ? s.floor || 0 : 0
    const floor = snap ? snap.floor : demoFloor
    const stock = snap ? snap.stock : preview ? preview.book(idx).length : 0
    const vol24h = snap ? snap.vol24h : 0
    const turnover24h = snap ? snap.turnover24h : 0
    const changePct = snap ? snap.changePct : 0
    const isReset = preview ? idx === 2 : s.code === 'weekly_reset'
    const topCard = snap?.topCard
    const card = buildMarketHoloCard({
      id: topCard?.card_id ?? idx + 1,
      skuIndex: idx,
      code: s.code,
      title: s.name,
      displayLabel: s.displayLabel || s.code,
      theme: topCard?.theme || s.theme,
      cardCode: topCard?.card_code || `${s.code}-001`,
      totalUnits: s.units,
      maxCoveredCost: topCard ? topCard.max_covered_cost : s.maxCoveredCost,
      usedCoveredCost: topCard ? topCard.used_covered_cost : s.usedCoveredCost,
      usedUnits: 0,
      expiresAt: topCard?.expires_at ?? null,
      createdAt: topCard?.created_at,
    })
    return {
      idx,
      code: s.code,
      name: s.name,
      displayLabel: s.displayLabel || s.code,
      units: s.units,
      isReset,
      floor,
      stock,
      vol24h,
      turnover24h,
      changePct,
      card,
    }
  }),
)

const filteredSkus = computed(() => {
  const q = search.value.trim().toLowerCase()
  if (!q) return skuCards.value
  return skuCards.value.filter((item) =>
    `${item.name} ${item.code} ${item.displayLabel}`.toLowerCase().includes(q),
  )
})

const marketIndex = computed(() => {
  const list = skuCards.value
  const totalStock = list.reduce((n, s) => n + s.stock, 0)
  const totalVol = list.reduce((n, s) => n + s.vol24h, 0)
  const totalTurnover = list.reduce((n, s) => n + s.turnover24h, 0)
  const priced = list.filter((s) => s.floor > 0)
  const lowestFloor = priced.length ? Math.min(...priced.map((s) => s.floor)) : 0
  return {
    skuCount: list.length,
    totalStock,
    totalVol,
    totalTurnover,
    lowestFloor,
  }
})

const boardRows = computed(() => {
  const list = skuCards.value.slice()
  if (boardTab.value === 'gainers') {
    return list.sort((a, b) => b.changePct - a.changePct).slice(0, 5)
  }
  if (boardTab.value === 'floor') {
    return list
      .filter((s) => s.floor > 0)
      .sort((a, b) => a.floor - b.floor)
      .slice(0, 5)
  }
  return list.sort((a, b) => b.vol24h - a.vol24h || b.stock - a.stock).slice(0, 5)
})

function openSku(item: { idx: number; code: string }, side?: 'buy' | 'sell') {
  const path = `/market/${preview ? item.idx : encodeURIComponent(item.code)}`
  void router.push(side ? { path, query: { side } } : path)
}
</script>

<template>
  <component :is="shellComponent">
    <p v-if="!series.length">{{ t(loading ? 'common.loading' : 'assets.empty') }}</p>
    <div v-else :class="inConsole ? 'asset-ui mk-landing' : 'mk-landing'">
      <!-- 发卡公示广播栏 + 单卡溯源检索 -->
      <MarketBroadcastBar ref="broadcastBarRef" @inspect="openProvenance" />

      <!-- Page Heading -->
      <header class="mk-head">
        <div>
          <h1>{{ t('assets.market') }}</h1>
          <p>按模型卡种浏览市场大盘与实时榜单，点击进入单品盘面查看材质包涂装与卡片 ID。</p>
        </div>
        <div class="mk-head-actions">
          <button class="mk-gacha-btn" @click="gachaOpen = true">
            <Icon name="sparkles" size="sm" />开卡包 · $0.25
          </button>
          <button class="primary" @click="managing = true">
            <Icon name="plus" size="sm" />{{ t('portal.sell') }} · {{ listed.length }}
          </button>
        </div>
      </header>

      <!-- 卡包开箱入口（克制实品货架风格） -->
      <section
        class="mk-unbox-banner"
        role="button"
        tabindex="0"
        @click="gachaOpen = true"
        @keydown.enter="gachaOpen = true"
      >
        <div class="ub-copy">
          <div class="ub-title-row">
            <h2>GPT-6 Luna 卡包</h2>
            <span class="ub-price mono">$0.25 / 包</span>
          </div>
          <p>每包开出 1 张满额封存卡（随机涂装与独立卡号），可直接激活自用或转手挂单。</p>
          <div class="ub-odds-strip mono">
            <span><i style="background:#94a3b8" />100K · 55%</span>
            <span><i style="background:#60a5fa" />200K · 28%</span>
            <span><i style="background:#c084fc" />500K · 12%</span>
            <span><i style="background:#f59e0b" />1M · 5%</span>
          </div>
          <div class="ub-cta-row">
            <button type="button" class="ub-cta" @click.stop="gachaOpen = true">
              开一包 · $0.25
            </button>
            <span class="ub-meta">支持单包手撕与五连开包</span>
          </div>
        </div>
        <div v-if="skuCards.length" class="ub-fan" aria-hidden="true">
          <div
            v-for="(item, idx) in skuCards.slice(0, 3)"
            :key="item.code"
            class="ub-fan-card"
            :class="`pos-${idx}`"
          >
            <RewardCardHolographic :card="item.card" />
          </div>
        </div>
      </section>

      <!-- 大盘总览 + 榜单 -->
      <section class="mk-hero-grid">
        <div class="mk-index-panel">
          <div class="mk-panel-label">市场大盘</div>
          <div class="mk-kpi-grid">
            <div class="mk-kpi">
              <small>在售类目</small>
              <strong>{{ marketIndex.skuCount }}</strong>
              <span>按模型 / 卡型分类</span>
            </div>
            <div class="mk-kpi">
              <small>在售卡片总量</small>
              <strong>{{ number(marketIndex.totalStock) }}</strong>
              <span>全部为封存满额卡</span>
            </div>
            <div class="mk-kpi">
              <small>全网最低地板</small>
              <strong class="amber">{{ marketIndex.lowestFloor ? money(marketIndex.lowestFloor) : '—' }}</strong>
              <span>当前可直购最低价</span>
            </div>
            <div class="mk-kpi">
              <small>24h 成交量 / 成交额</small>
              <strong>{{ number(marketIndex.totalVol) }}</strong>
              <span>约 {{ money(marketIndex.totalTurnover) }}</span>
            </div>
          </div>

          <div class="mk-materials-bar" aria-label="材质包图鉴">
            <span class="mat-label">涂装材质包</span>
            <div class="mat-swatches">
              <span
                v-for="pack in MATERIAL_PACKS"
                :key="pack.id"
                class="mat-chip"
                :title="pack.name"
              >
                <i :style="{ background: pack.swatch }" />
                {{ pack.name }}
              </span>
            </div>
          </div>
        </div>

        <aside class="mk-board-panel">
          <div class="mk-board-head">
            <span class="mk-panel-label">实时榜单</span>
            <div class="mk-board-tabs" role="tablist">
              <button
                type="button"
                role="tab"
                class="board-tab"
                :class="{ active: boardTab === 'hot' }"
                @click="boardTab = 'hot'"
              >
                热销
              </button>
              <button
                type="button"
                role="tab"
                class="board-tab"
                :class="{ active: boardTab === 'gainers' }"
                @click="boardTab = 'gainers'"
              >
                涨幅
              </button>
              <button
                type="button"
                role="tab"
                class="board-tab"
                :class="{ active: boardTab === 'floor' }"
                @click="boardTab = 'floor'"
              >
                低价
              </button>
            </div>
          </div>

          <div class="mk-board-list">
            <button
              v-for="(row, rank) in boardRows"
              :key="row.code"
              type="button"
              class="board-row"
              @click="openSku(row)"
            >
              <span class="board-rank" :class="{ top: rank < 3 }">{{ rank + 1 }}</span>
              <span class="board-thumb">
                <RewardCardHolographic :card="row.card" compact />
              </span>
              <span class="board-name">
                <b>{{ row.name }}</b>
                <small>{{ row.displayLabel }} · 在售 {{ row.stock }}</small>
              </span>
              <span class="board-metric">
                <strong class="amber">{{ row.floor ? money(row.floor) : '—' }}</strong>
                <small :class="row.changePct >= 0 ? 'up' : 'down'">
                  <template v-if="boardTab === 'hot'">24h {{ row.vol24h }} 张</template>
                  <template v-else>{{ row.changePct >= 0 ? '+' : '' }}{{ row.changePct.toFixed(2) }}%</template>
                </small>
              </span>
            </button>
            <p v-if="!boardRows.length" class="board-empty">暂无榜单数据</p>
          </div>
        </aside>
      </section>

      <!-- 按模型 / 卡面类型罗列 -->
      <section class="mk-catalog">
        <div class="mk-catalog-head">
          <div>
            <h2>卡面分类货架</h2>
            <p>选择对应模型卡种进入 BUFF 风格在售盘面，按材质包涂装与自定义 ID 挑选。</p>
          </div>
          <input
            v-model="search"
            type="search"
            class="mk-search"
            placeholder="搜索模型 / 卡种名称"
          />
        </div>

        <div class="mk-sku-grid">
          <div
            v-for="item in filteredSkus"
            :key="item.code"
            role="button"
            tabindex="0"
            class="sku-card"
            @click="openSku(item)"
            @keydown.enter="openSku(item)"
          >
            <div class="sku-card-cover">
              <RewardCardHolographic :card="item.card" />
            </div>
            <div class="sku-card-body">
              <div class="sku-card-top">
                <strong class="sku-card-title">{{ item.name }}</strong>
                <span class="sku-card-model">{{ item.displayLabel }}</span>
              </div>
              <div class="sku-card-spec">
                <span>{{ item.isReset ? '7日消费重置卡' : `${number(Math.round(item.units / 10))} eToken` }}</span>
                <span>在售 {{ item.stock }} 张</span>
              </div>
              <div class="sku-card-foot">
                <div>
                  <small>地板价</small>
                  <strong class="amber">{{ item.floor ? money(item.floor) : '—' }}</strong>
                </div>
                <span class="sku-change" :class="item.changePct >= 0 ? 'up' : 'down'">
                  {{ item.changePct >= 0 ? '+' : '' }}{{ item.changePct.toFixed(2) }}%
                </span>
              </div>
              <div class="sku-quick-actions">
                <button type="button" class="qa-btn is-buy" @click.stop="openSku(item, 'buy')">
                  买入
                </button>
                <button type="button" class="qa-btn is-sell" @click.stop="openSku(item, 'sell')">
                  卖出
                </button>
              </div>
            </div>
          </div>
        </div>
        <p v-if="!filteredSkus.length" class="mk-empty">没有找到匹配的卡种分类</p>
      </section>

      <ManageListings v-if="managing" @close="managing = false" />
      <CardProvenanceModal :open="provenanceOpen" :code="provenanceCode" @close="provenanceOpen = false" />
      <GachaDrawerModal
        :open="gachaOpen"
        @close="gachaOpen = false"
        @drawn="onGachaDrawn"
        @go-sell="onGachaGoSell"
      />
    </div>
  </component>
</template>

<style scoped>
.mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-variant-numeric: tabular-nums;
}

.mk-head-actions {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.mk-gacha-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 0 16px;
  height: 38px;
  border-radius: 10px;
  border: 1px solid rgba(245, 158, 11, 0.55);
  background: linear-gradient(180deg, #272216 0%, #19150d 100%);
  color: #fde68a;
  font-size: 13.5px;
  font-weight: 700;
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease, transform 0.12s ease;
}

.mk-gacha-btn:hover {
  border-color: #f59e0b;
  background: linear-gradient(180deg, #352d1a 0%, #221c10 100%);
  transform: translateY(-1px);
}

.mk-unbox-banner {
  position: relative;
  display: grid;
  grid-template-columns: 1fr 360px;
  gap: 24px;
  align-items: center;
  padding: 20px 24px;
  border-radius: 16px;
  border: 1px solid var(--line);
  background: var(--surface);
  cursor: pointer;
  overflow: hidden;
  transition: border-color 0.16s ease, background 0.16s ease;
}

.mk-unbox-banner:hover {
  border-color: var(--line-strong);
  background: color-mix(in srgb, var(--surface) 92%, #ffffff 3%);
}

.ub-title-row {
  display: flex;
  align-items: baseline;
  gap: 12px;
  margin-bottom: 6px;
  flex-wrap: wrap;
}

.ub-copy h2 {
  margin: 0;
  font-size: 20px;
  font-weight: 700;
  color: var(--text);
  letter-spacing: -0.015em;
}

.ub-price {
  font-size: 14px;
  font-weight: 700;
  color: #f59e0b;
}

.ub-copy p {
  margin: 0 0 12px;
  font-size: 13px;
  line-height: 1.5;
  color: var(--muted);
  max-width: 560px;
}

.ub-odds-strip {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 14px;
}

.ub-odds-strip span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 9px;
  border-radius: 6px;
  font-size: 11.5px;
  color: var(--text);
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.ub-odds-strip i {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  display: inline-block;
}

.ub-cta-row {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.ub-cta {
  height: 36px;
  padding: 0 18px;
  border-radius: 9px;
  border: 0;
  background: #f3f4f6;
  color: #111827;
  font-size: 13px;
  font-weight: 700;
  cursor: pointer;
  transition: background 0.14s ease;
}

.ub-cta:hover {
  background: #ffffff;
}

.ub-meta {
  font-size: 12px;
  color: var(--muted);
}

.ub-fan {
  position: relative;
  height: 132px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.ub-fan-card {
  position: absolute;
  width: 196px;
  pointer-events: none;
  transition: transform 0.25s cubic-bezier(0.22, 1, 0.36, 1);
  filter: drop-shadow(0 14px 24px rgba(0, 0, 0, 0.55));
}

.ub-fan-card.pos-0 {
  transform: translateX(-64px) rotate(-10deg) scale(0.92);
  z-index: 1;
}

.ub-fan-card.pos-1 {
  transform: translateY(-4px) scale(1);
  z-index: 3;
}

.ub-fan-card.pos-2 {
  transform: translateX(64px) rotate(10deg) scale(0.92);
  z-index: 2;
}

.mk-unbox-banner:hover .ub-fan-card.pos-0 {
  transform: translateX(-76px) rotate(-13deg) scale(0.94);
}

.mk-unbox-banner:hover .ub-fan-card.pos-2 {
  transform: translateX(76px) rotate(13deg) scale(0.94);
}

@media (max-width: 860px) {
  .mk-unbox-banner {
    grid-template-columns: 1fr;
  }
  .ub-fan {
    display: none;
  }
}

.sku-quick-actions {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 7px;
  margin-top: 8px;
}

.qa-btn {
  height: 32px;
  border-radius: 8px;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  border: 1px solid transparent;
  transition: background 0.14s ease, border-color 0.14s ease;
}

.qa-btn.is-buy {
  background: rgba(37, 99, 235, 0.16);
  border-color: rgba(59, 130, 246, 0.4);
  color: #bfdbfe;
}

.qa-btn.is-buy:hover {
  background: #2563eb;
  color: #ffffff;
}

.qa-btn.is-sell {
  background: rgba(217, 119, 6, 0.15);
  border-color: rgba(245, 158, 11, 0.4);
  color: #fde68a;
}

.qa-btn.is-sell:hover {
  background: #d97706;
  color: #111827;
}
.mk-landing {
  display: flex;
  flex-direction: column;
  gap: 20px;
  min-width: 0;
}

.mk-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px;
}

.mk-head h1 {
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.mk-head p {
  margin-top: 4px;
  font-size: 13px;
  color: var(--muted);
}

/* 大盘 + 榜单 */
.mk-hero-grid {
  display: grid;
  grid-template-columns: minmax(0, 1.35fr) minmax(300px, 0.95fr);
  gap: 16px;
  align-items: stretch;
}

.mk-index-panel,
.mk-board-panel {
  border-radius: 16px;
  padding: 18px 20px;
  background: var(--surface);
  border: 1px solid var(--line);
  min-width: 0;
}

.mk-index-panel {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 16px;
  background:
    radial-gradient(ellipse at 10% 10%, rgba(56, 189, 248, 0.1), transparent 52%),
    radial-gradient(ellipse at 90% 90%, rgba(245, 158, 11, 0.08), transparent 52%),
    var(--surface);
}

.mk-panel-label {
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.06em;
  color: var(--muted);
}

.mk-kpi-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.mk-kpi {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 14px 16px;
  border-radius: 12px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.mk-kpi small {
  font-size: 12px;
  color: var(--muted);
}

.mk-kpi strong {
  font-size: 24px;
  font-weight: 800;
  letter-spacing: -0.02em;
  font-variant-numeric: tabular-nums;
  line-height: 1.15;
}

.mk-kpi span {
  font-size: 11.5px;
  color: var(--muted);
}

.amber {
  color: #f59e0b;
}

.up {
  color: #10b981;
}

.down {
  color: #ef4444;
}

/* 材质包图鉴 */
.mk-materials-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.mat-label {
  font-size: 11.5px;
  color: var(--muted);
  white-space: nowrap;
}

.mat-swatches {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.mat-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11.5px;
  padding: 3px 8px;
  border-radius: 999px;
  color: var(--text);
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.mat-chip i {
  width: 10px;
  height: 10px;
  border-radius: 999px;
  display: block;
}

/* 实时榜单 */
.mk-board-panel {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.mk-board-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.mk-board-tabs {
  display: inline-flex;
  gap: 3px;
  padding: 3px;
  border-radius: 8px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.board-tab {
  padding: 4px 10px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--muted);
  background: transparent;
}

.board-tab.active {
  color: #ffffff;
  background: #4776c9;
  font-weight: 600;
}

.mk-board-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.board-row {
  display: grid;
  grid-template-columns: 20px 56px minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 8px 10px;
  border-radius: 10px;
  text-align: left;
  background: var(--surface-2);
  border: 1px solid transparent;
  transition: border-color 0.15s ease, transform 0.15s ease;
}

.board-row:hover {
  border-color: var(--line-strong);
  transform: translateX(2px);
}

.board-rank {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 13px;
  font-weight: 700;
  color: var(--muted);
  text-align: center;
}

.board-rank.top {
  color: #fbbf24;
}

.board-thumb {
  width: 56px;
  display: block;
}

.board-name {
  display: flex;
  flex-direction: column;
  min-width: 0;
}

.board-name b {
  font-size: 13px;
  font-weight: 600;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.board-name small {
  font-size: 11px;
  color: var(--muted);
}

.board-metric {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  font-variant-numeric: tabular-nums;
}

.board-metric strong {
  font-size: 14px;
  font-weight: 700;
}

.board-metric small {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
}

.board-empty {
  text-align: center;
  font-size: 12.5px;
  color: var(--muted);
  padding: 20px 0;
}

/* 卡面分类货架 */
.mk-catalog {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.mk-catalog-head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 10px;
}

.mk-catalog-head h2 {
  font-size: 18px;
  font-weight: 700;
}

.mk-catalog-head p {
  font-size: 12.5px;
  color: var(--muted);
  margin-top: 2px;
}

.mk-search {
  height: 36px;
  width: 220px;
  padding: 0 12px;
  border-radius: 9px;
  font-size: 13px;
  color: var(--text);
  background: var(--surface);
  border: 1px solid var(--line);
}

.mk-sku-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(276px, 1fr));
  gap: 16px;
}

.sku-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 12px;
  border-radius: 16px;
  text-align: left;
  background: var(--surface);
  border: 1px solid var(--line);
  transition: transform 0.2s var(--ease), border-color 0.2s var(--ease), box-shadow 0.2s var(--ease);
}

.sku-card:hover {
  transform: translateY(-3px);
  border-color: var(--line-strong);
  box-shadow: 0 16px 32px -20px rgba(2, 6, 23, 0.72);
}

.sku-card-cover {
  width: 100%;
}

.sku-card-body {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 0 2px;
}

.sku-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.sku-card-title {
  font-size: 15px;
  font-weight: 700;
  color: var(--text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sku-card-model {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  padding: 2px 7px;
  border-radius: 6px;
  color: var(--muted);
  background: var(--surface-2);
  border: 1px solid var(--line);
  white-space: nowrap;
}

.sku-card-spec {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--muted);
}

.sku-card-foot {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  padding-top: 6px;
  border-top: 1px solid var(--line);
}

.sku-card-foot small {
  display: block;
  font-size: 11px;
  color: var(--muted);
}

.sku-card-foot strong {
  font-size: 20px;
  font-weight: 800;
  font-variant-numeric: tabular-nums;
  line-height: 1.1;
}

.sku-change {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
  font-weight: 600;
}

.mk-empty {
  text-align: center;
  padding: 36px 0;
  color: var(--muted);
  font-size: 13px;
}

@media (max-width: 980px) {
  .mk-hero-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 560px) {
  .mk-kpi-grid {
    grid-template-columns: 1fr;
  }
}
</style>
