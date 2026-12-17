<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { usePreviewStore, series, sum, number, type Card } from '@/mock/store'
import { rewardCardsAPI, type ModelTokenCard, type RewardCardTheme } from '@/api/rewardCards'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import Icon from '@/components/icons/Icon.vue'

const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const currentIndex = ref(0)
const realCards = ref<ModelTokenCard[]>([])
const loading = ref(false)

const themesBySku: RewardCardTheme[] = ['obsidian-gold', 'cyber-cyan', 'obsidian-gold', 'holo-prism']
const modelPatternsBySku: string[][] = [
  ['claude-sonnet-*'],
  ['gpt-6.3-*'],
  ['weekly-reset'],
  ['claude-*', 'gpt-*', 'gemini-*'],
]

function toModelTokenCard(card: Card, idx: number): ModelTokenCard {
  const s = series[card.sku]
  const total = Math.max(s.units, card.left)
  return {
    id: card.id,
    user_id: p.user.id,
    title: s.name,
    display_label: s.displayLabel,
    card_code: card.code,
    theme: themesBySku[card.sku] ?? 'obsidian-gold',
    model_patterns: modelPatternsBySku[card.sku] ?? ['*'],
    platforms: [],
    priority: Math.max(1, 10 - idx),
    status: card.status === 'pending_claim' ? 'pending_claim' : 'active',
    total_units: total,
    used_units: Math.max(0, total - card.left),
    reserved_units: 0,
    expires_at: null,
    created_at: new Date().toISOString(),
  }
}

async function loadCards() {
  if (isMock) return
  loading.value = true
  try {
    const res = await rewardCardsAPI.list()
    realCards.value = res.cards ?? []
  } catch {
    realCards.value = []
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadCards()
})

const activeRealCards = computed(() =>
  realCards.value.filter((c) => c.status === 'active'),
)

const sealedRealCards = computed(() =>
  realCards.value.filter((c) => c.status === 'sealed'),
)

const pendingRealCards = computed(() =>
  realCards.value.filter((c) => c.status === 'pending_claim'),
)

const activeCount = computed(() => (isMock ? p.active.length : activeRealCards.value.length))
const sealedCount = computed(() => (isMock ? p.sealed.length : sealedRealCards.value.length))
const pendingCount = computed(() => (isMock ? 0 : pendingRealCards.value.length))

const statusBadgeText = computed(() => {
  if (activeCount.value > 0 && sealedCount.value > 0) {
    return `${activeCount.value} 生效 · ${sealedCount.value} 未启用`
  }
  if (activeCount.value > 0) return `${activeCount.value} 张生效中`
  if (sealedCount.value > 0) return `${sealedCount.value} 张未启用`
  return '0 张可用'
})

const vaultLinkText = computed(() => {
  if (pendingCount.value > 0 && sealedCount.value > 0) {
    return `卡包 (${pendingCount.value} 待领 · ${sealedCount.value} 未启用)`
  }
  if (pendingCount.value > 0) return `卡包 (${pendingCount.value} 待领)`
  return `卡包 (${sealedCount.value} 未启用)`
})

const showcaseCards = computed<ModelTokenCard[]>(() => {
  if (isMock) {
    return [...p.active, ...p.sealed].slice(0, 8).map((card, idx) => toModelTokenCard(card, idx))
  }
  return [...activeRealCards.value, ...sealedRealCards.value].slice(0, 8)
})

const activeCard = computed(() => {
  if (!showcaseCards.value.length) return null
  const idx = currentIndex.value % showcaseCards.value.length
  return showcaseCards.value[idx]
})

function sumRemainingEtoken(cards: ModelTokenCard[]) {
  return cards.reduce((acc, c) => {
    const remUnits = Math.max(0, c.total_units - c.used_units - c.reserved_units)
    return acc + Math.round(remUnits / 10)
  }, 0)
}

const totalActiveEtoken = computed(() => {
  if (isMock) return sum(p.active, (c) => c.left)
  return sumRemainingEtoken(activeRealCards.value)
})

const totalSealedEtoken = computed(() => {
  if (isMock) return sum(p.sealed, (c) => c.left)
  return sumRemainingEtoken(sealedRealCards.value)
})

const totalDisplayEtoken = computed(() => totalActiveEtoken.value + totalSealedEtoken.value)

const balanceCaption = computed(() => {
  if (activeCount.value > 0 && sealedCount.value > 0) {
    return `生效 ${number(totalActiveEtoken.value)} · 未启用 ${number(totalSealedEtoken.value)}`
  }
  if (activeCount.value > 0) return '生效中总余额 · 缓存越高越耐用'
  if (sealedCount.value > 0) return '未启用总额度 · 可交易或手动启用'
  return '可用总余额 · 缓存越高越耐用'
})

function prevCard() {
  if (!showcaseCards.value.length) return
  currentIndex.value = (currentIndex.value - 1 + showcaseCards.value.length) % showcaseCards.value.length
}

function nextCard() {
  if (!showcaseCards.value.length) return
  currentIndex.value = (currentIndex.value + 1) % showcaseCards.value.length
}
</script>

<template>
  <section class="surface reward-showcase">
    <div class="line">
      <div class="flex items-center gap-2">
        <h3>我的奖励卡</h3>
        <span class="tag">{{ statusBadgeText }}</span>
      </div>
      <RouterLink class="link" to="/reward-cards">
        {{ vaultLinkText }}<Icon name="chevronRight" size="sm" />
      </RouterLink>
    </div>

    <div v-if="activeCard" class="showcase-stage">
      <Transition name="card-flip" mode="out-in">
        <RewardCardHolographic :key="activeCard.id" :card="activeCard" />
      </Transition>
    </div>
    <p v-else class="py-8 text-center text-xs text-[var(--muted)]">
      {{ loading ? '正在加载奖励卡…' : '暂无可用奖励卡，可前往卡包拆封或交易市场获取' }}
    </p>

    <div class="showcase-footer">
      <div class="min-w-0">
        <small class="block text-[11px] text-[var(--muted)]">{{ balanceCaption }}</small>
        <strong class="text-sm font-semibold tabular-nums">{{ number(totalDisplayEtoken) }} eToken</strong>
      </div>

      <div v-if="showcaseCards.length > 1" class="showcase-nav">
        <button type="button" class="nav-circle" aria-label="上一张卡" @click="prevCard">
          <Icon name="chevronLeft" size="xs" />
        </button>
        <div class="nav-dots">
          <button
            v-for="(c, i) in showcaseCards"
            :key="c.id"
            type="button"
            class="nav-dot"
            :class="{ active: i === currentIndex % showcaseCards.length }"
            :aria-label="'切换到第 ' + (i + 1) + ' 张奖励卡'"
            @click="currentIndex = i"
          />
        </div>
        <button type="button" class="nav-circle" aria-label="下一张卡" @click="nextCard">
          <Icon name="chevronRight" size="xs" />
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.reward-showcase {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 14px;
}

.showcase-stage {
  width: 100%;
  max-width: 380px;
  margin-inline: auto;
}

.showcase-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.showcase-nav {
  display: flex;
  align-items: center;
  gap: 6px;
}

.nav-circle {
  width: 26px;
  height: 26px;
  border-radius: 999px;
  display: grid;
  place-items: center;
  background: var(--surface-2);
  border: 1px solid var(--line);
  color: var(--text);
  transition: border-color 0.2s var(--ease), color 0.2s var(--ease);
}

.nav-circle:hover {
  border-color: var(--accent);
  color: var(--accent);
}

.nav-dots {
  display: flex;
  align-items: center;
  gap: 4px;
}

.nav-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--line-strong);
  transition: width 0.24s cubic-bezier(0.22, 1, 0.36, 1), background 0.24s ease;
}

.nav-dot.active {
  width: 16px;
  background: var(--accent);
}

.card-flip-enter-active,
.card-flip-leave-active {
  transition: opacity 0.24s cubic-bezier(0.22, 1, 0.36, 1), transform 0.24s cubic-bezier(0.22, 1, 0.36, 1);
}

.card-flip-enter-from {
  opacity: 0;
  transform: translateX(14px) scale(0.97);
}

.card-flip-leave-to {
  opacity: 0;
  transform: translateX(-14px) scale(0.97);
}
</style>
