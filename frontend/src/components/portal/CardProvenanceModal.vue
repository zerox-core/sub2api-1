<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import * as api from '@/api/portalEcosystem'
import { buildMarketHoloCard } from '@/composables/usePortalMarket'
import RewardCardHolographic from '@/components/rewards/RewardCardHolographic.vue'
import { classifyCardId, deriveCardPattern } from '@/components/rewards/cardPatterns'
import Icon from '@/components/icons/Icon.vue'
import { formatCostAmount } from '@/utils/rewardCard'

const props = defineProps<{
  open: boolean
  code: string
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const loading = ref(false)
const errorMsg = ref('')
const data = ref<api.CardProvenance | null>(null)
const inputCode = ref('')
const isMockMode = import.meta.env.VITE_MOCK_API === '1'

const holoCard = computed(() => {
  if (!data.value) return null
  return buildMarketHoloCard({
    id: data.value.card_id,
    skuIndex: 0,
    code: data.value.sku_code,
    cardCode: data.value.card_code,
    title: data.value.title,
    displayLabel: data.value.display_label,
    theme: data.value.theme,
    totalUnits: data.value.total_units,
    maxCoveredCost: data.value.max_covered_cost,
    usedCoveredCost: data.value.used_covered_cost,
    usedUnits: 0,
    expiresAt: data.value.expires_at ?? null,
    createdAt: data.value.created_at,
  })
})

const patternMeta = computed(() => {
  if (!data.value) return null
  return deriveCardPattern({
    cardCode: data.value.card_code || `#${data.value.card_id}`,
    id: data.value.card_id,
    skuCode: data.value.sku_code,
    theme: data.value.theme,
  })
})

const idMeta = computed(() => classifyCardId(data.value?.card_code || ''))

function statusLabel(status: string): string {
  const map: Record<string, string> = {
    sealed: '未启用（封存）',
    listed: '挂单中',
    active: '已激活使用',
    exhausted: '已耗尽',
    revoked: '已撤销',
  }
  return map[status] || status
}

function eventLabel(t: string): string {
  const map: Record<string, string> = {
    issued: '发放 / 铸造',
    listed: '挂单出售',
    traded: '市场成交',
    activated: '拆封激活',
  }
  return map[t] || t
}

function formatTime(iso: string): string {
  try {
    return new Date(iso).toLocaleString('zh-CN', { hour12: false })
  } catch {
    return iso
  }
}

function formatTokens(units: number): string {
  return Math.round(units / 10).toLocaleString()
}

async function fetchCode(code: string) {
  const cleaned = code.trim()
  if (!cleaned) return
  inputCode.value = cleaned
  loading.value = true
  errorMsg.value = ''
  data.value = null
  if (isMockMode) {
    const now = new Date().toISOString()
    data.value = {
      card_id: 901,
      card_code: cleaned,
      sku_code: 'GPT-6-LUNA-200K',
      title: 'GPT-6 Luna 畅用卡 200K',
      display_label: 'gpt-6-luna',
      theme: 'aurora-nebula',
      total_units: 2000000,
      status: 'sealed',
      source: 'gacha_draw',
      issuer_name: '星河抽卡机',
      recipient_name: 'K***7',
      created_at: now,
      events: [
        {
          event_type: 'issued',
          actor: '星河抽卡机',
          target: 'K***7',
          detail: '抽卡机开出 GPT-6 Luna 畅用卡 200K（GPT-6-LUNA-200K）',
          created_at: now,
        },
      ],
    }
    loading.value = false
    return
  }
  try {
    data.value = await api.cardProvenance(cleaned)
  } catch {
    errorMsg.value = `未找到编号为「${cleaned}」的卡片记录，请检查卡号或数字 ID。`
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.open, props.code] as const,
  ([isOpen, code]) => {
    if (isOpen && code) {
      void fetchCode(code)
    }
  },
  { immediate: true },
)
</script>

<template>
  <Teleport to="body">
    <div v-if="open" class="prov-mask" @click.self="emit('close')">
      <div class="prov-modal" role="dialog" aria-modal="true" aria-label="单卡溯源链路">
        <header class="prov-head">
          <div>
            <h3>单卡溯源链路</h3>
            <p>仅展示当前查询的这一张卡片的公开流转记录，不暴露持有者其他资产与用量隐私</p>
          </div>
          <button type="button" class="prov-close" aria-label="关闭" @click="emit('close')">
            <Icon name="x" size="sm" />
          </button>
        </header>

        <form class="prov-search" @submit.prevent="fetchCode(inputCode)">
          <input v-model="inputCode" type="text" placeholder="输入卡号（如 NOVA-888、星河）或数字 ID" />
          <button type="submit" :disabled="loading || !inputCode.trim()">查询</button>
        </form>

        <div v-if="loading" class="prov-state">正在检索卡片链路...</div>
        <div v-else-if="errorMsg" class="prov-state is-err">{{ errorMsg }}</div>
        <div v-else-if="data" class="prov-body">
          <div class="prov-card-wrap">
            <div v-if="holoCard" class="prov-card-box">
              <RewardCardHolographic :card="holoCard" />
            </div>
            <div class="prov-meta">
              <div class="prov-row">
                <span>卡号 ID</span>
                <strong class="mono">#{{ data.card_code }}</strong>
                <em class="prov-badge">{{ idMeta.kindLabel }}</em>
              </div>
              <div class="prov-row">
                <span>规格类目</span>
                <strong>{{ data.title }}（{{ formatTokens(data.total_units) }} eToken）</strong>
              </div>
              <div class="prov-row">
                <span>抵扣成本</span>
                <strong>{{ formatCostAmount(data.used_covered_cost) }} / {{ data.max_covered_cost == null ? '不限上限' : formatCostAmount(data.max_covered_cost) }}</strong>
              </div>
              <div v-if="patternMeta" class="prov-row">
                <span>封面涂装</span>
                <strong>{{ patternMeta.material.name }} · {{ patternMeta.seedLabel }}</strong>
              </div>
              <div class="prov-row">
                <span>当前状态</span>
                <strong class="status-pill">{{ statusLabel(data.status) }}</strong>
              </div>
              <div class="prov-row">
                <span>发卡来源</span>
                <strong>{{ data.source === 'gacha_draw' ? '星河抽卡机' : '管理员发卡' }} · {{ data.issuer_name }} → {{ data.recipient_name }}</strong>
              </div>
              <div class="prov-row">
                <span>发放时间</span>
                <strong>{{ formatTime(data.created_at) }}</strong>
              </div>
            </div>
          </div>

          <section class="prov-timeline">
            <h4>生命周期链路（{{ data.events.length }}）</h4>
            <ol>
              <li v-for="(ev, idx) in data.events" :key="`${ev.event_type}-${idx}`">
                <span class="tl-dot" :class="`is-${ev.event_type}`" />
                <div class="tl-main">
                  <div class="tl-top">
                    <strong>{{ eventLabel(ev.event_type) }}</strong>
                    <time>{{ formatTime(ev.created_at) }}</time>
                  </div>
                  <p>{{ ev.detail }}</p>
                  <small>
                    操作方：{{ ev.actor }}<template v-if="ev.target"> → 接收方：{{ ev.target }}</template>
                  </small>
                </div>
              </li>
            </ol>
          </section>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.prov-mask {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: rgba(2, 6, 23, 0.72);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.prov-modal {
  width: min(720px, 100%);
  max-height: 90vh;
  overflow-y: auto;
  border-radius: 16px;
  border: 1px solid rgba(148, 163, 184, 0.24);
  background: #0f172a;
  color: #e2e8f0;
  padding: 20px;
  box-shadow: 0 24px 60px rgba(0, 0, 0, 0.55);
}

.prov-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
  margin-bottom: 14px;
}

.prov-head h3 {
  margin: 0 0 4px;
  font-size: 18px;
  font-weight: 700;
  color: #f8fafc;
}

.prov-head p {
  margin: 0;
  font-size: 12px;
  color: #94a3b8;
}

.prov-close {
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

.prov-search {
  display: flex;
  gap: 8px;
  margin-bottom: 16px;
}

.prov-search input {
  flex: 1 1 auto;
  height: 36px;
  padding: 0 12px;
  border-radius: 10px;
  border: 1px solid rgba(148, 163, 184, 0.28);
  background: rgba(15, 23, 42, 0.9);
  color: #f8fafc;
  font-size: 13px;
}

.prov-search button {
  height: 36px;
  padding: 0 16px;
  border-radius: 10px;
  border: 0;
  background: #0ea5e9;
  color: #fff;
  font-weight: 600;
  cursor: pointer;
}

.prov-search button:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.prov-state {
  padding: 28px 16px;
  text-align: center;
  color: #94a3b8;
  font-size: 13px;
}

.prov-state.is-err {
  color: #fca5a5;
}

.prov-card-wrap {
  display: grid;
  grid-template-columns: 260px 1fr;
  gap: 16px;
  align-items: center;
  padding: 14px;
  border-radius: 12px;
  background: rgba(30, 41, 59, 0.45);
  border: 1px solid rgba(148, 163, 184, 0.16);
  margin-bottom: 18px;
}

.prov-card-box {
  width: 260px;
}

.prov-meta {
  display: flex;
  flex-direction: column;
  gap: 8px;
  font-size: 12.5px;
}

.prov-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.prov-row > span {
  color: #94a3b8;
  min-width: 58px;
}

.prov-row .mono {
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  color: #38bdf8;
}

.prov-badge {
  font-style: normal;
  font-size: 11px;
  padding: 1px 7px;
  border-radius: 999px;
  background: rgba(56, 189, 248, 0.16);
  color: #7dd3fc;
}

.status-pill {
  color: #fbbf24;
}

.prov-timeline h4 {
  margin: 0 0 10px;
  font-size: 13px;
  color: #cbd5e1;
}

.prov-timeline ol {
  margin: 0;
  padding: 0;
  list-style: none;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.prov-timeline li {
  display: flex;
  gap: 10px;
  align-items: flex-start;
  padding: 10px 12px;
  border-radius: 10px;
  background: rgba(30, 41, 59, 0.4);
  border: 1px solid rgba(148, 163, 184, 0.14);
}

.tl-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  margin-top: 5px;
  flex: none;
  background: #38bdf8;
}

.tl-dot.is-traded {
  background: #22c55e;
}

.tl-dot.is-listed {
  background: #f59e0b;
}

.tl-dot.is-activated {
  background: #c084fc;
}

.tl-main {
  flex: 1 1 auto;
  min-width: 0;
}

.tl-top {
  display: flex;
  justify-content: space-between;
  gap: 8px;
  font-size: 13px;
}

.tl-top time {
  color: #64748b;
  font-size: 11.5px;
}

.tl-main p {
  margin: 3px 0;
  font-size: 12.5px;
  color: #e2e8f0;
}

.tl-main small {
  color: #94a3b8;
  font-size: 11.5px;
}

@media (max-width: 640px) {
  .prov-card-wrap {
    grid-template-columns: 1fr;
  }
  .prov-card-box {
    width: 100%;
  }
}
</style>
