<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import * as api from '@/api/portalEcosystem'
import { buildMarketHoloCard } from '@/composables/usePortalMarket'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import { classifyCardId, deriveCardPattern } from '@/components/rewards/cardPatterns'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{
  open: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'drawn', result: api.GachaDrawResult): void
  (e: 'go-sell', skuCode: string): void
}>()

interface ReelSlot {
  id: string
  tier: string
  tierLabel: string
  title: string
  theme: string
  displayLabel: string
  totalUnits: number
}

const pool = ref<api.GachaPoolInfo | null>(null)
const drawing = ref(false)
const spinning = ref(false)
const errorMsg = ref('')
const result = ref<api.GachaDrawResult | null>(null)
const reel = ref<ReelSlot[]>([])
const reelOffset = ref(0)
const reelTransition = ref('none')
let spinTimer: number | null = null

const SLOT_WIDTH = 148
const SLOT_GAP = 10
const WIN_INDEX = 32

const tierColorMap: Record<string, string> = {
  common: '#38bdf8',
  rare: '#a855f7',
  epic: '#ec4899',
  legendary: '#f59e0b',
}

const resultCard = computed(() => {
  if (!result.value) return null
  return buildMarketHoloCard({
    id: result.value.card_id,
    skuIndex: 0,
    code: result.value.sku_code,
    cardCode: result.value.card_code,
    title: result.value.title,
    displayLabel: result.value.display_label,
    theme: result.value.theme,
    totalUnits: result.value.total_units,
    usedUnits: 0,
    createdAt: result.value.created_at,
  })
})

const resultPattern = computed(() => {
  if (!result.value) return null
  return deriveCardPattern({
    cardCode: result.value.card_code,
    id: result.value.card_id,
    skuCode: result.value.sku_code,
    theme: result.value.theme,
  })
})

const resultIdMeta = computed(() => classifyCardId(result.value?.card_code || ''))

function buildReel(winning?: api.GachaDrawResult): ReelSlot[] {
  const entries = pool.value?.entries ?? []
  const themes = pool.value?.themes ?? ['obsidian-gold', 'cyber-cyan', 'holo-prism']
  const list: ReelSlot[] = []
  for (let i = 0; i < 40; i++) {
    if (winning && i === WIN_INDEX) {
      list.push({
        id: `win-${winning.card_id}`,
        tier: winning.tier,
        tierLabel: winning.tier_label,
        title: winning.title,
        theme: winning.theme,
        displayLabel: winning.display_label,
        totalUnits: winning.total_units,
      })
      continue
    }
    const e = entries.length ? entries[Math.floor(Math.random() * entries.length)] : null
    list.push({
      id: `slot-${i}-${Math.random()}`,
      tier: e?.tier ?? 'common',
      tierLabel: e?.tier_label ?? '普通',
      title: e?.title ?? 'GPT-6 Luna 轻量卡',
      theme: themes[Math.floor(Math.random() * themes.length)],
      displayLabel: e?.display_label ?? 'gpt-6-luna',
      totalUnits: e?.total_units ?? 1000000,
    })
  }
  return list
}

function clearSpinTimer() {
  if (spinTimer != null) {
    window.clearTimeout(spinTimer)
    spinTimer = null
  }
}

async function loadPool() {
  try {
    pool.value = await api.gachaPool()
    if (!reel.value.length) reel.value = buildReel()
  } catch {
    errorMsg.value = '奖池配置加载失败，请稍后重试。'
  }
}

function finishSpin() {
  clearSpinTimer()
  spinning.value = false
  drawing.value = false
}

function skipAnimation() {
  if (!spinning.value) return
  reelTransition.value = 'none'
  const centerJitter = 0
  reelOffset.value = WIN_INDEX * (SLOT_WIDTH + SLOT_GAP) + centerJitter
  finishSpin()
}

async function handleDraw() {
  if (drawing.value || spinning.value) return
  errorMsg.value = ''
  result.value = null
  drawing.value = true

  try {
    const res = await api.gachaDraw()
    result.value = res
    emit('drawn', res)

    reelTransition.value = 'none'
    reelOffset.value = 0
    reel.value = buildReel(res)
    spinning.value = true

    // Double rAF so initial offset commits before GPU transform transition starts
    requestAnimationFrame(() => {
      requestAnimationFrame(() => {
        const jitter = Math.floor(Math.random() * 44) - 22
        reelTransition.value = 'transform 4.4s cubic-bezier(0.12, 0.85, 0.14, 1)'
        reelOffset.value = WIN_INDEX * (SLOT_WIDTH + SLOT_GAP) + jitter
      })
    })

    spinTimer = window.setTimeout(() => {
      finishSpin()
    }, 4600)
  } catch (err: unknown) {
    drawing.value = false
    spinning.value = false
    const message =
      (err as { response?: { data?: { message?: string } } })?.response?.data?.message ||
      '抽卡失败，请确认付费余额充足后重试。'
    errorMsg.value = message
  }
}

function formatTokens(units: number): string {
  const tokens = Math.round(units / 10)
  if (tokens >= 1_000_000) return `${(tokens / 1_000_000).toFixed(tokens % 1_000_000 === 0 ? 0 : 1)}M`
  return `${Math.round(tokens / 1000)}K`
}

watch(
  () => props.open,
  (isOpen) => {
    if (isOpen) {
      errorMsg.value = ''
      void loadPool()
    } else {
      clearSpinTimer()
      spinning.value = false
      drawing.value = false
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => clearSpinTimer())
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="gacha-mask" @click.self="emit('close')">
      <div class="gacha-modal" role="dialog" aria-modal="true" aria-label="星河抽卡开箱">
        <header class="gacha-head">
          <div>
            <h3>星河抽卡开箱</h3>
            <p>
              每次消耗 <strong>${{ ((pool?.cost_cents ?? 25) / 100).toFixed(2) }}</strong> 付费余额，
              服务端随机抽取 1 张未启用卡（随机涂装 + 多样化卡号 ID），可自用或直接上架市场
            </p>
          </div>
          <button type="button" class="gacha-close" aria-label="关闭" @click="emit('close')">
            <Icon name="x" size="sm" />
          </button>
        </header>

        <!-- CS-style horizontal reel -->
        <div class="reel-stage">
          <div class="reel-pointer" aria-hidden="true" />
          <div
            class="reel-track"
            :style="{
              transform: `translate3d(calc(50% - ${SLOT_WIDTH / 2}px - ${reelOffset}px), 0, 0)`,
              transition: reelTransition,
            }"
          >
            <div
              v-for="slot in reel"
              :key="slot.id"
              class="reel-slot"
              :style="{ '--tier-c': tierColorMap[slot.tier] || '#38bdf8' }"
            >
              <span class="slot-tier">{{ slot.tierLabel }}</span>
              <strong>{{ slot.displayLabel }}</strong>
              <em>{{ formatTokens(slot.totalUnits) }} eToken</em>
            </div>
          </div>
        </div>

        <div class="gacha-actions">
          <button
            v-if="spinning"
            type="button"
            class="btn-skip"
            @click="skipAnimation"
          >
            跳过动画
          </button>
          <button
            v-else
            type="button"
            class="btn-draw"
            :disabled="drawing"
            @click="handleDraw"
          >
            {{ drawing ? '抽取中...' : `立即抽卡（$${((pool?.cost_cents ?? 25) / 100).toFixed(2)}）` }}
          </button>
        </div>

        <p v-if="errorMsg" class="gacha-err">{{ errorMsg }}</p>

        <!-- Result reveal -->
        <section v-if="result && !spinning && resultCard" class="gacha-result">
          <div class="res-card">
            <RewardCardHolographic :card="resultCard" />
          </div>
          <div class="res-info">
            <span class="res-tier" :style="{ '--tier-c': tierColorMap[result.tier] || '#38bdf8' }">
              {{ result.tier_label }}掉落
            </span>
            <h4>{{ result.title }}</h4>
            <p class="res-line">
              卡号 ID：<code>#{{ result.card_code }}</code>
              <em>{{ resultIdMeta.kindLabel }}</em>
            </p>
            <p v-if="resultPattern" class="res-line">
              涂装材质：<strong>{{ resultPattern.material.name }}</strong> · {{ resultPattern.seedLabel }}
            </p>
            <p class="res-line">
              剩余付费余额：<strong>${{ result.paid_after.toFixed(2) }}</strong>
            </p>
            <div class="res-btns">
              <button type="button" class="btn-secondary" @click="emit('close')">放入卡包</button>
              <button type="button" class="btn-sell" @click="emit('go-sell', result.sku_code)">立即去挂单</button>
            </div>
          </div>
        </section>

        <!-- Fixed probability disclosure -->
        <section v-if="pool?.entries?.length" class="gacha-odds">
          <h4>公示概率表（固定透明概率）</h4>
          <div class="odds-grid">
            <div
              v-for="e in pool.entries"
              :key="e.sku_code"
              class="odds-chip"
              :style="{ '--tier-c': tierColorMap[e.tier] || '#38bdf8' }"
            >
              <span class="odds-tier">{{ e.tier_label }}</span>
              <strong>{{ formatTokens(e.total_units) }} eToken</strong>
              <em>{{ e.probability_pct }}%</em>
            </div>
          </div>
        </section>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.gacha-mask {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: rgba(2, 6, 23, 0.78);
  backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.gacha-modal {
  width: min(760px, 100%);
  max-height: 92vh;
  overflow-y: auto;
  border-radius: 18px;
  border: 1px solid rgba(168, 85, 247, 0.32);
  background: linear-gradient(180deg, #0f172a 0%, #090d1a 100%);
  color: #e2e8f0;
  padding: 20px;
  box-shadow: 0 28px 80px rgba(0, 0, 0, 0.65);
}

.gacha-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 16px;
}

.gacha-head h3 {
  margin: 0 0 4px;
  font-size: 19px;
  font-weight: 800;
  background: linear-gradient(90deg, #c084fc, #38bdf8, #fbbf24);
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
}

.gacha-head p {
  margin: 0;
  font-size: 12.5px;
  color: #94a3b8;
}

.gacha-close {
  border: 1px solid rgba(148, 163, 184, 0.28);
  background: rgba(30, 41, 59, 0.7);
  color: #cbd5e1;
  border-radius: 8px;
  width: 30px;
  height: 30px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
}

.reel-stage {
  position: relative;
  height: 118px;
  border-radius: 14px;
  border: 1px solid rgba(148, 163, 184, 0.24);
  background: rgba(2, 6, 23, 0.85);
  overflow: hidden;
  display: flex;
  align-items: center;
  mask-image: linear-gradient(90deg, transparent, #000 56px, #000 calc(100% - 56px), transparent);
}

.reel-pointer {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 50%;
  width: 2px;
  transform: translateX(-50%);
  background: linear-gradient(180deg, #fbbf24, #f59e0b, #fbbf24);
  box-shadow: 0 0 12px rgba(251, 191, 36, 0.9);
  z-index: 5;
  pointer-events: none;
}

.reel-track {
  display: flex;
  align-items: center;
  gap: 10px;
  will-change: transform;
}

.reel-slot {
  flex: 0 0 148px;
  height: 92px;
  border-radius: 11px;
  border: 1px solid color-mix(in srgb, var(--tier-c) 55%, transparent);
  background: linear-gradient(160deg, color-mix(in srgb, var(--tier-c) 18%, #0f172a), #0b1120);
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  padding: 8px;
  text-align: center;
}

.slot-tier {
  font-size: 11px;
  font-weight: 700;
  color: var(--tier-c);
}

.reel-slot strong {
  font-size: 12.5px;
  color: #f8fafc;
}

.reel-slot em {
  font-style: normal;
  font-size: 11px;
  color: #94a3b8;
}

.gacha-actions {
  display: flex;
  justify-content: center;
  margin: 16px 0 10px;
}

.btn-draw,
.btn-skip,
.btn-sell,
.btn-secondary {
  height: 40px;
  padding: 0 22px;
  border-radius: 10px;
  font-size: 13.5px;
  font-weight: 700;
  cursor: pointer;
  border: 0;
}

.btn-draw {
  background: linear-gradient(90deg, #8b5cf6, #0ea5e9);
  color: #fff;
  box-shadow: 0 8px 24px rgba(139, 92, 246, 0.35);
}

.btn-draw:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-skip {
  background: rgba(51, 65, 85, 0.9);
  color: #f8fafc;
  border: 1px solid rgba(148, 163, 184, 0.35);
}

.gacha-err {
  text-align: center;
  color: #fca5a5;
  font-size: 12.5px;
  margin: 6px 0 0;
}

.gacha-result {
  margin-top: 14px;
  padding: 16px;
  border-radius: 14px;
  border: 1px solid rgba(251, 191, 36, 0.35);
  background: rgba(30, 41, 59, 0.5);
  display: grid;
  grid-template-columns: 260px 1fr;
  gap: 16px;
  align-items: center;
}

.res-card {
  width: 260px;
}

.res-tier {
  display: inline-block;
  font-size: 11px;
  font-weight: 700;
  padding: 2px 9px;
  border-radius: 999px;
  color: var(--tier-c);
  background: color-mix(in srgb, var(--tier-c) 16%, transparent);
  margin-bottom: 6px;
}

.res-info h4 {
  margin: 0 0 8px;
  font-size: 16px;
  color: #f8fafc;
}

.res-line {
  margin: 4px 0;
  font-size: 12.5px;
  color: #cbd5e1;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}

.res-line code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  color: #38bdf8;
}

.res-line em {
  font-style: normal;
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 999px;
  background: rgba(56, 189, 248, 0.14);
  color: #7dd3fc;
}

.res-btns {
  display: flex;
  gap: 10px;
  margin-top: 12px;
}

.btn-secondary {
  height: 34px;
  padding: 0 14px;
  background: rgba(51, 65, 85, 0.85);
  color: #e2e8f0;
  font-size: 12.5px;
}

.btn-sell {
  height: 34px;
  padding: 0 14px;
  background: #f59e0b;
  color: #0f172a;
  font-size: 12.5px;
}

.gacha-odds {
  margin-top: 16px;
  padding-top: 14px;
  border-top: 1px solid rgba(148, 163, 184, 0.16);
}

.gacha-odds h4 {
  margin: 0 0 10px;
  font-size: 12.5px;
  color: #94a3b8;
}

.odds-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.odds-chip {
  border-radius: 10px;
  padding: 8px 10px;
  border: 1px solid color-mix(in srgb, var(--tier-c) 38%, transparent);
  background: rgba(15, 23, 42, 0.72);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.odds-tier {
  font-size: 11px;
  font-weight: 700;
  color: var(--tier-c);
}

.odds-chip strong {
  font-size: 12.5px;
  color: #f8fafc;
}

.odds-chip em {
  font-style: normal;
  font-size: 11.5px;
  color: #94a3b8;
}

@media (max-width: 640px) {
  .gacha-result {
    grid-template-columns: 1fr;
  }
  .res-card {
    width: 100%;
  }
  .odds-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
