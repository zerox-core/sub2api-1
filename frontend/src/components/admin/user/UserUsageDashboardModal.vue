<template>
  <BaseDialog
    :show="show"
    :title="dialogTitle"
    width="extra-wide"
    :close-on-click-outside="true"
    @close="emit('close')"
  >
    <div v-if="user" class="space-y-5">
      <!-- User Summary Header -->
      <div
        class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-gray-200 bg-gray-50/80 px-4 py-3 dark:border-dark-700 dark:bg-dark-800/70"
      >
        <div class="flex min-w-0 items-center gap-3">
          <div
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-primary-100 text-sm font-semibold text-primary-700 dark:bg-primary-900/40 dark:text-primary-300"
          >
            {{ (user.email || user.username || '#').charAt(0).toUpperCase() }}
          </div>
          <div class="min-w-0">
            <div class="flex flex-wrap items-center gap-2">
              <span class="truncate font-semibold text-gray-900 dark:text-white">{{ user.email }}</span>
              <span class="rounded bg-gray-200/80 px-1.5 py-0.5 font-mono text-xs text-gray-600 dark:bg-dark-700 dark:text-dark-300">
                #{{ user.id }}
              </span>
              <span
                v-if="user.username"
                class="text-xs text-gray-500 dark:text-dark-400"
              >
                @{{ user.username }}
              </span>
              <span
                :class="[
                  'inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium',
                  user.status === 'active'
                    ? 'bg-emerald-100 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300'
                    : 'bg-red-100 text-red-700 dark:bg-red-900/30 dark:text-red-300'
                ]"
              >
                {{ user.status === 'active' ? '正常' : '已禁用' }}
              </span>
            </div>
            <div class="mt-0.5 flex flex-wrap items-center gap-3 text-xs text-gray-500 dark:text-dark-400">
              <span>当前余额：<strong class="text-gray-900 dark:text-white">${{ user.balance.toFixed(2) }}</strong></span>
              <span v-if="user.notes" class="max-w-md truncate" :title="user.notes">备注：{{ user.notes }}</span>
            </div>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            class="btn btn-primary btn-sm"
            @click="emit('grant-reward-card', user)"
          >
            <Icon name="gift" size="xs" class="mr-1" />
            发放奖励卡
          </button>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            @click="emit('deposit', user)"
          >
            <Icon name="plus" size="xs" class="mr-1" />
            充值
          </button>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="loading"
            @click="loadDashboard"
          >
            <Icon name="refresh" size="xs" :class="loading ? 'animate-spin' : ''" />
          </button>
        </div>
      </div>

      <!-- Time Range & Granularity Bar -->
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="inline-flex rounded-lg border border-gray-200 bg-gray-50 p-0.5 dark:border-dark-700 dark:bg-dark-800">
          <button
            v-for="preset in rangePresets"
            :key="preset.key"
            type="button"
            class="rounded-md px-3 py-1.5 text-xs font-medium transition-colors"
            :class="selectedRange === preset.key
              ? 'bg-white text-primary-600 shadow-sm dark:bg-dark-700 dark:text-primary-400'
              : 'text-gray-600 hover:text-gray-900 dark:text-dark-300 dark:hover:text-white'"
            @click="selectRange(preset.key)"
          >
            {{ preset.label }}
          </button>
        </div>

        <div class="flex items-center gap-3">
          <span class="text-xs text-gray-500 dark:text-dark-400">
            统计区间：{{ dateRange.startDate }} ~ {{ dateRange.endDate }}
          </span>
          <div class="inline-flex rounded-lg border border-gray-200 bg-gray-50 p-0.5 dark:border-dark-700 dark:bg-dark-800">
            <button
              type="button"
              class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
              :class="granularity === 'day'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-700 dark:text-dark-400'"
              @click="changeGranularity('day')"
            >
              按天
            </button>
            <button
              type="button"
              class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
              :class="granularity === 'hour'
                ? 'bg-white text-gray-900 shadow-sm dark:bg-dark-700 dark:text-white'
                : 'text-gray-500 hover:text-gray-700 dark:text-dark-400'"
              @click="changeGranularity('hour')"
            >
              按小时
            </button>
          </div>
        </div>
      </div>

      <!-- Error Banner -->
      <div
        v-if="errorMsg"
        class="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-700 dark:border-red-900/50 dark:bg-red-950/30 dark:text-red-300"
      >
        {{ errorMsg }}
      </div>

      <!-- KPI Summary Cards -->
      <div class="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <div class="card p-3.5">
          <div class="text-xs text-gray-500 dark:text-dark-400">总请求数</div>
          <div class="mt-1 text-xl font-bold tabular-nums text-gray-900 dark:text-white">
            {{ (usageStats?.total_requests ?? 0).toLocaleString() }}
          </div>
          <div class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            平均耗时 {{ formatDuration(usageStats?.average_duration_ms ?? 0) }}
          </div>
        </div>

        <div class="card p-3.5">
          <div class="text-xs text-gray-500 dark:text-dark-400">总 Token</div>
          <div class="mt-1 text-xl font-bold tabular-nums text-gray-900 dark:text-white">
            {{ formatTokens(usageStats?.total_tokens ?? 0) }}
          </div>
          <div class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            缓存命中率 {{ cacheHitRate }} · 输出 {{ formatTokens(usageStats?.total_output_tokens ?? 0) }}
          </div>
        </div>

        <div class="card p-3.5">
          <div class="text-xs text-gray-500 dark:text-dark-400">用户计费（实际 / 标准）</div>
          <div class="mt-1 text-xl font-bold tabular-nums text-emerald-600 dark:text-emerald-400">
            ${{ formatCost(usageStats?.total_actual_cost ?? 0) }}
          </div>
          <div class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            官方标准价 ${{ formatCost(usageStats?.total_cost ?? 0) }}
          </div>
        </div>

        <div class="card p-3.5">
          <div class="text-xs text-gray-500 dark:text-dark-400">上游账号成本</div>
          <div class="mt-1 text-xl font-bold tabular-nums text-amber-600 dark:text-amber-400">
            ${{ formatCost(usageStats?.total_account_cost ?? 0) }}
          </div>
          <div class="mt-1 text-xs text-gray-500 dark:text-dark-400">
            奖励卡 {{ userCards.length }} 张（生效 {{ activeCardCount }}）
          </div>
        </div>
      </div>

      <!-- Charts Row -->
      <div class="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <TokenUsageTrend :trend-data="trendData" :loading="loading" />
        <ModelDistributionChart
          :model-stats="modelStats"
          :loading="loading"
          :enable-breakdown="false"
          :show-account-cost="true"
          :show-metric-toggle="true"
          :metric="modelMetric"
          @update:metric="modelMetric = $event"
        />
      </div>

      <!-- User Reward Cards Overview -->
      <div class="card p-4">
        <div class="mb-3 flex items-center justify-between gap-2">
          <h4 class="text-sm font-semibold text-gray-900 dark:text-white">
            用户奖励卡（最近 {{ userCards.length }} / {{ userCardsTotal }} 张）
          </h4>
          <button
            type="button"
            class="text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
            @click="emit('grant-reward-card', user)"
          >
            + 立即发卡
          </button>
        </div>

        <div v-if="cardsLoading" class="py-6 text-center text-xs text-gray-500 dark:text-dark-400">
          正在加载奖励卡...
        </div>
        <div v-else-if="userCards.length === 0" class="py-6 text-center text-xs text-gray-500 dark:text-dark-400">
          该用户暂无奖励卡记录
        </div>
        <div v-else class="overflow-x-auto">
          <table class="w-full text-xs">
            <thead>
              <tr class="border-b border-gray-100 text-left text-gray-500 dark:border-dark-700 dark:text-dark-400">
                <th class="pb-2 pr-3">卡片</th>
                <th class="pb-2 pr-3">状态</th>
                <th class="pb-2 pr-3 text-right">剩余 / 总 eToken</th>
                <th class="pb-2 pr-3 text-right">已抵扣 / 成本上限</th>
                <th class="pb-2 text-right">发放时间</th>
              </tr>
            </thead>
            <tbody class="divide-y divide-gray-100 dark:divide-dark-700">
              <tr v-for="card in userCards" :key="card.id">
                <td class="py-2 pr-3">
                  <div class="font-medium text-gray-900 dark:text-white">{{ card.title }}</div>
                  <div class="font-mono text-[11px] text-gray-400">
                    #{{ card.id }} · {{ card.card_code || '-' }}
                  </div>
                </td>
                <td class="py-2 pr-3">
                  <span class="badge" :class="statusBadgeClass(card.status)">
                    {{ statusLabel(card.status) }}
                  </span>
                </td>
                <td class="py-2 pr-3 text-right tabular-nums text-gray-700 dark:text-dark-200">
                  {{ formatETokens(Math.max(0, card.total_units - card.used_units - card.reserved_units)) }}
                  /
                  {{ formatETokens(card.total_units) }}
                </td>
                <td class="py-2 pr-3 text-right tabular-nums text-gray-700 dark:text-dark-200">
                  {{ formatCostAmount(card.used_covered_cost) }}
                  /
                  {{ card.max_covered_cost != null ? formatCostAmount(card.max_covered_cost) : '不限' }}
                </td>
                <td class="py-2 text-right text-gray-500 dark:text-dark-400">
                  {{ card.created_at ? formatDateTime(card.created_at) : '-' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </div>

    <template #footer>
      <div class="flex justify-end">
        <button type="button" class="btn btn-secondary" @click="emit('close')">
          关闭
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import TokenUsageTrend from '@/components/charts/TokenUsageTrend.vue'
import ModelDistributionChart from '@/components/charts/ModelDistributionChart.vue'
import { adminAPI } from '@/api/admin'
import type { AdminUsageStatsResponse } from '@/api/admin/usage'
import rewardCardsAPI, { type AdminRewardCardItem, type RewardCardStatus } from '@/api/rewardCards'
import { formatCostAmount } from '@/utils/rewardCard'
import { formatDateTime } from '@/utils/format'
import type { AdminUser, ModelStat, TrendDataPoint } from '@/types'

type RangeKey = 'today' | '7d' | '30d' | '90d'

const props = defineProps<{
  show: boolean
  user: AdminUser | null
}>()

const emit = defineEmits<{
  close: []
  'grant-reward-card': [user: AdminUser]
  deposit: [user: AdminUser]
}>()

const rangePresets: { key: RangeKey; label: string }[] = [
  { key: 'today', label: '今日' },
  { key: '7d', label: '近 7 天' },
  { key: '30d', label: '近 30 天' },
  { key: '90d', label: '近 90 天' }
]

const selectedRange = ref<RangeKey>('7d')
const granularity = ref<'day' | 'hour'>('day')
const modelMetric = ref<'tokens' | 'actual_cost'>('actual_cost')

const loading = ref(false)
const cardsLoading = ref(false)
const errorMsg = ref('')

const usageStats = ref<AdminUsageStatsResponse | null>(null)
const trendData = ref<TrendDataPoint[]>([])
const modelStats = ref<ModelStat[]>([])
const userCards = ref<AdminRewardCardItem[]>([])
const userCardsTotal = ref(0)

let loadSeq = 0

const dialogTitle = computed(() => {
  if (!props.user) return '用户数据面板'
  return `用户数据面板 · ${props.user.email}`
})

function formatLocalYMD(date: Date): string {
  const y = date.getFullYear()
  const m = String(date.getMonth() + 1).padStart(2, '0')
  const d = String(date.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}

const dateRange = computed(() => {
  const end = new Date()
  const start = new Date(end)
  if (selectedRange.value === '7d') {
    start.setDate(end.getDate() - 6)
  } else if (selectedRange.value === '30d') {
    start.setDate(end.getDate() - 29)
  } else if (selectedRange.value === '90d') {
    start.setDate(end.getDate() - 89)
  }
  return {
    startDate: formatLocalYMD(start),
    endDate: formatLocalYMD(end)
  }
})

const cacheHitRate = computed(() => {
  const s = usageStats.value
  if (!s) return '0.0%'
  const promptTotal = (s.total_input_tokens ?? 0) + (s.total_cache_read_tokens ?? 0) + (s.total_cache_creation_tokens ?? 0)
  if (promptTotal <= 0) return '0.0%'
  return `${(((s.total_cache_read_tokens ?? 0) / promptTotal) * 100).toFixed(1)}%`
})

const activeCardCount = computed(() =>
  userCards.value.filter((c) => c.status === 'active').length
)

function selectRange(key: RangeKey) {
  selectedRange.value = key
  granularity.value = key === 'today' ? 'hour' : 'day'
  void loadDashboard()
}

function changeGranularity(g: 'day' | 'hour') {
  if (granularity.value === g) return
  granularity.value = g
  void loadDashboard()
}

async function loadDashboard() {
  if (!props.user) return
  const seq = ++loadSeq
  const userId = props.user.id
  const { startDate, endDate } = dateRange.value
  const timezone = Intl.DateTimeFormat().resolvedOptions().timeZone

  loading.value = true
  cardsLoading.value = true
  errorMsg.value = ''

  const [statsRes, trendRes, modelsRes, cardsRes] = await Promise.allSettled([
    adminAPI.usage.getStats({
      user_id: userId,
      start_date: startDate,
      end_date: endDate,
      timezone
    }),
    adminAPI.dashboard.getUsageTrend({
      user_id: userId,
      start_date: startDate,
      end_date: endDate,
      granularity: granularity.value
    }),
    adminAPI.dashboard.getModelStats({
      user_id: userId,
      start_date: startDate,
      end_date: endDate
    }),
    rewardCardsAPI.adminList({
      user_id: userId,
      page: 1,
      page_size: 10
    })
  ])

  if (seq !== loadSeq) return

  const errors: string[] = []
  if (statsRes.status === 'fulfilled') {
    usageStats.value = statsRes.value
  } else {
    usageStats.value = null
    errors.push('汇总统计加载失败')
  }

  if (trendRes.status === 'fulfilled') {
    trendData.value = trendRes.value.trend ?? []
  } else {
    trendData.value = []
    errors.push('趋势数据加载失败')
  }

  if (modelsRes.status === 'fulfilled') {
    modelStats.value = modelsRes.value.models ?? []
  } else {
    modelStats.value = []
    errors.push('模型分布加载失败')
  }

  if (cardsRes.status === 'fulfilled') {
    userCards.value = cardsRes.value.items ?? []
    userCardsTotal.value = cardsRes.value.total ?? 0
  } else {
    userCards.value = []
    userCardsTotal.value = 0
  }

  if (errors.length > 0) {
    errorMsg.value = errors.join('；')
  }

  loading.value = false
  cardsLoading.value = false
}

watch(
  () => [props.show, props.user?.id] as const,
  ([isOpen, userId]) => {
    if (isOpen && userId) {
      void loadDashboard()
    }
  },
  { immediate: true }
)

function formatTokens(value: number): string {
  if (value >= 1_000_000_000) return `${(value / 1_000_000_000).toFixed(2)}B`
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(2)}M`
  if (value >= 1_000) return `${(value / 1_000).toFixed(2)}K`
  return value.toLocaleString()
}

function formatETokens(units: number): string {
  return formatTokens(Math.round(units / 10))
}

function formatCost(value: number): string {
  if (!Number.isFinite(value)) return '0.00'
  if (value >= 1000) return `${(value / 1000).toFixed(2)}K`
  if (value >= 1) return value.toFixed(2)
  if (value >= 0.01) return value.toFixed(3)
  return value.toFixed(4)
}

function formatDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return '-'
  if (ms >= 1000) return `${(ms / 1000).toFixed(2)}s`
  return `${Math.round(ms)}ms`
}

function statusLabel(status: RewardCardStatus): string {
  const map: Record<RewardCardStatus, string> = {
    pending_claim: '待领取',
    sealed: '未启用',
    listed: '挂单中',
    active: '生效中',
    exhausted: '已耗尽',
    expired: '已过期',
    revoked: '已撤销'
  }
  return map[status] || status
}

function statusBadgeClass(status: RewardCardStatus): string {
  if (status === 'active') return 'badge-success'
  if (status === 'pending_claim') return 'badge-warning'
  if (status === 'sealed' || status === 'listed') return 'badge-primary'
  return 'badge-gray'
}

defineExpose({ reload: loadDashboard })
</script>
