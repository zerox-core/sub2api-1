<script setup lang="ts">
import { onMounted, ref } from 'vue'
import * as api from '@/api/portalEcosystem'
import Icon from '@/components/icons/Icon.vue'
import { formatCostAmount } from '@/utils/rewardCard'

const emit = defineEmits<{
  (e: 'inspect', code: string): void
}>()

const items = ref<api.MarketBroadcast[]>([])
const loading = ref(false)
const queryCode = ref('')
const isMockMode = import.meta.env.VITE_MOCK_API === '1'

const MOCK_BROADCASTS: api.MarketBroadcast[] = [
  {
    id: 901,
    event_type: 'admin_grant',
    card_id: 901,
    card_code: 'NOVA-888',
    sku_code: 'GPT-6-LUNA-200K',
    title: 'GPT-6 Luna 畅用卡 200K',
    display_label: 'gpt-6-luna',
    theme: 'obsidian-gold',
    total_units: 2000000,
    actor_name: 'A***n',
    recipient_name: 'K***7',
    created_at: new Date().toISOString(),
  },
  {
    id: 902,
    event_type: 'gacha_draw',
    card_id: 902,
    card_code: '星河01',
    sku_code: 'GPT-6-LUNA-1M',
    title: 'GPT-6 Luna 典藏卡 1M',
    display_label: 'gpt-6-luna',
    theme: 'aurora-nebula',
    total_units: 10000000,
    actor_name: '星河抽卡机',
    recipient_name: '摸***猫',
    created_at: new Date().toISOString(),
  },
  {
    id: 903,
    event_type: 'gacha_draw',
    card_id: 903,
    card_code: '8888',
    sku_code: 'GPT-6-LUNA-500K',
    title: 'GPT-6 Luna 进阶卡 500K',
    display_label: 'gpt-6-luna',
    theme: 'crimson-velvet',
    total_units: 5000000,
    actor_name: '星河抽卡机',
    recipient_name: '小***水',
    created_at: new Date().toISOString(),
  },
]

async function load() {
  if (isMockMode) {
    items.value = MOCK_BROADCASTS
    return
  }
  loading.value = true
  try {
    const res = await api.marketBroadcasts(20)
    items.value = res.broadcasts ?? []
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
}

function submitSearch() {
  const code = queryCode.value.trim()
  if (!code) return
  emit('inspect', code)
}

function formatUnits(units: number): string {
  const tokens = Math.round(units / 10)
  if (tokens >= 1_000_000) return `${(tokens / 1_000_000).toFixed(tokens % 1_000_000 === 0 ? 0 : 1)}M`
  if (tokens >= 1_000) return `${Math.round(tokens / 1_000)}K`
  return `${tokens}`
}

onMounted(() => {
  void load()
})

defineExpose({ reload: load })
</script>

<template>
  <div class="broadcast-bar">
    <div class="bb-label">
      <span class="bb-dot" aria-hidden="true" />
      <span>发卡公示</span>
    </div>

    <div class="bb-ticker">
      <span v-if="loading && !items.length" class="bb-empty">正在同步发卡记录...</span>
      <span v-else-if="!items.length" class="bb-empty">暂无公开的发卡 / 抽卡记录，可在右侧按 ID 溯源单张卡片</span>
      <div v-else class="bb-track" :style="{ '--bb-dur': `${Math.max(24, items.length * 7)}s` }">
        <button
          v-for="row in [...items, ...items]"
          :key="`${row.id}-${row.card_code}-${Math.random()}`"
          type="button"
          class="bb-chip"
          :class="row.event_type === 'gacha_draw' ? 'is-gacha' : 'is-admin'"
          @click="emit('inspect', row.card_code)"
        >
          <span class="bb-tag">{{ row.event_type === 'gacha_draw' ? '抽卡' : '发卡' }}</span>
          <span class="bb-actor">{{ row.actor_name }}</span>
          <span class="bb-arrow">→</span>
          <span class="bb-recip">{{ row.recipient_name }}</span>
          <strong class="bb-card">{{ row.display_label || row.sku_code }} {{ formatUnits(row.total_units) }}</strong>
          <span class="bb-cap">{{ formatCostAmount(row.used_covered_cost) }} / {{ row.max_covered_cost == null ? '不限' : formatCostAmount(row.max_covered_cost) }}</span>
          <code class="bb-code">#{{ row.card_code }}</code>
        </button>
      </div>
    </div>

    <form class="bb-search" @submit.prevent="submitSearch">
      <input
        v-model="queryCode"
        type="text"
        placeholder="输入卡号/ID 溯源"
        aria-label="按卡号或ID溯源"
      />
      <button type="submit" :disabled="!queryCode.trim()">
        <Icon name="search" size="xs" />
        <span>溯源</span>
      </button>
    </form>
  </div>
</template>

<style scoped>
.broadcast-bar {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 12px;
  border-radius: 12px;
  border: 1px solid rgba(56, 189, 248, 0.24);
  background: linear-gradient(90deg, rgba(15, 23, 42, 0.92), rgba(17, 24, 39, 0.86));
  margin-bottom: 14px;
  min-width: 0;
  overflow: hidden;
}

.bb-label {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 700;
  color: #38bdf8;
  padding: 3px 8px;
  border-radius: 999px;
  background: rgba(56, 189, 248, 0.14);
  white-space: nowrap;
}

.bb-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: #38bdf8;
  box-shadow: 0 0 8px rgba(56, 189, 248, 0.85);
}

.bb-ticker {
  flex: 1 1 auto;
  min-width: 0;
  overflow: hidden;
  mask-image: linear-gradient(90deg, transparent, #000 24px, #000 calc(100% - 24px), transparent);
}

.bb-track {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  width: max-content;
  animation: bb-marquee var(--bb-dur, 32s) linear infinite;
}

.bb-ticker:hover .bb-track {
  animation-play-state: paused;
}

@keyframes bb-marquee {
  from {
    transform: translateX(0);
  }
  to {
    transform: translateX(-50%);
  }
}

.bb-empty {
  font-size: 12px;
  color: rgba(148, 163, 184, 0.86);
  white-space: nowrap;
}

.bb-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 3px 9px;
  border-radius: 999px;
  border: 1px solid rgba(148, 163, 184, 0.22);
  background: rgba(30, 41, 59, 0.65);
  color: #e2e8f0;
  font-size: 11.5px;
  white-space: nowrap;
  cursor: pointer;
  transition: border-color 0.15s ease, background 0.15s ease;
}

.bb-chip:hover {
  border-color: rgba(56, 189, 248, 0.55);
  background: rgba(30, 41, 59, 0.95);
}

.bb-tag {
  font-size: 10.5px;
  font-weight: 700;
  padding: 1px 6px;
  border-radius: 999px;
  background: rgba(245, 158, 11, 0.18);
  color: #fbbf24;
}

.bb-chip.is-gacha .bb-tag {
  background: rgba(168, 85, 247, 0.2);
  color: #c084fc;
}

.bb-actor,
.bb-recip {
  color: #cbd5e1;
}

.bb-arrow {
  color: #64748b;
}

.bb-card {
  color: #f8fafc;
  font-weight: 600;
}

.bb-code {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 11px;
  color: #38bdf8;
}

.bb-search {
  flex: none;
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.bb-search input {
  width: 148px;
  height: 28px;
  padding: 0 9px;
  border-radius: 8px;
  border: 1px solid rgba(148, 163, 184, 0.28);
  background: rgba(15, 23, 42, 0.85);
  color: #f8fafc;
  font-size: 12px;
  outline: none;
}

.bb-search input:focus {
  border-color: #38bdf8;
}

.bb-search button {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 28px;
  padding: 0 10px;
  border-radius: 8px;
  border: 1px solid rgba(56, 189, 248, 0.45);
  background: rgba(56, 189, 248, 0.16);
  color: #e0f2fe;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
}

.bb-search button:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

@media (max-width: 720px) {
  .broadcast-bar {
    flex-wrap: wrap;
  }
  .bb-search {
    width: 100%;
  }
  .bb-search input {
    flex: 1 1 auto;
    width: auto;
  }
}
</style>
