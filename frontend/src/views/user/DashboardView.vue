<template>
  <AppLayout>
    <div class="dashboard space-y-5">
      <div v-if="loading" class="flex items-center justify-center py-12"><LoadingSpinner /></div>
      <template v-else-if="stats">
        <UserDashboardStats :stats="stats" :balance="user?.balance || 0" :is-simple="authStore.isSimpleMode" :platform-quotas="platformQuotas" />
        <WidgetGrid>
          <template #cards>
            <AssetWidget v-if="preview" kind="cards" />
        <router-link
          v-else-if="!authStore.isSimpleMode && (rewards.activeCards.length || rewards.pendingCards.length)"
          to="/reward-cards" class="card flex flex-wrap items-center gap-3 px-5 py-4 text-sm hover:border-primary-400"
        >
          <Icon name="gift" class="text-primary-500" />
          <span class="font-semibold text-gray-900 dark:text-white">{{ t('rewardCards.title') }}</span>
          <span v-if="rewards.activeCards.length" class="text-gray-600 dark:text-dark-300">
            {{ t('rewardCards.available', { count: rewards.activeCards.length, tokens: remainingTokens.toLocaleString() }) }}
          </span>
          <span v-if="rewards.pendingCards.length" class="badge badge-warning">
            {{ t('rewardCards.pendingCount', { count: rewards.pendingCards.length }) }}
          </span>
          <Icon name="chevronRight" size="sm" class="ml-auto text-gray-400" />
        </router-link>
          </template>
          <template #wallet><AssetWidget kind="wallet" /></template>
          <template #market><AssetWidget kind="market" /></template>
          <template #pool><AssetWidget kind="pool" /></template>
          <template v-for="part in ['filters','models','trend']" :key="part" #[part]>
            <UserDashboardCharts :section="part" v-model:startDate="startDate" v-model:endDate="endDate" v-model:granularity="granularity" :loading="loadingCharts" :trend="trendData" :models="modelStats" @dateRangeChange="loadCharts" @granularityChange="loadCharts" @refresh="refreshAll" />
          </template>
          <template #recent><UserDashboardRecentUsage :data="recentUsage" :loading="loadingUsage" /></template>
          <template #actions><UserDashboardQuickActions /></template>
        </WidgetGrid>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import WidgetGrid from '@/components/dashboard/WidgetGrid.vue'
import AssetWidget from '@/components/assets/AssetWidget.vue'
import { usePreviewStore } from '@/mock/store'
import { watch } from 'vue'
const preview = import.meta.env.VITE_MOCK_API === '1' ? usePreviewStore() : null
import { ref, computed, onMounted } from 'vue'; import { useAuthStore } from '@/stores/auth'; import { usageAPI, type UserDashboardStats as UserStatsType } from '@/api/usage'
import AppLayout from '@/components/layout/AppLayout.vue'; import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import UserDashboardStats from '@/components/user/dashboard/UserDashboardStats.vue'; import UserDashboardCharts from '@/components/user/dashboard/UserDashboardCharts.vue'
import UserDashboardRecentUsage from '@/components/user/dashboard/UserDashboardRecentUsage.vue'; import UserDashboardQuickActions from '@/components/user/dashboard/UserDashboardQuickActions.vue'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { cardBalance, useRewardCardsStore } from '@/stores/rewardCards'

const { t } = useI18n()
const rewards = useRewardCardsStore()
const remainingTokens = computed(() =>
  rewards.activeCards.reduce((total, card) => total + cardBalance(card).remaining, 0)
)
const authStore = useAuthStore(); const user = computed(() => authStore.user)
const stats = ref<UserStatsType | null>(null); const loading = ref(false); const loadingUsage = ref(false); const loadingCharts = ref(false)
const trendData = ref<TrendDataPoint[]>([]); const modelStats = ref<ModelStat[]>([]); const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)

const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000))); const endDate = ref(formatDateLocalInput(new Date())); const granularity = ref('day')

const loadStats = async () => { loading.value = true; try { await authStore.refreshUser(); stats.value = await usageAPI.getDashboardStats() } catch (error) { console.error('Failed to load dashboard stats:', error) } finally { loading.value = false } }
const loadCharts = async () => { loadingCharts.value = true; try { const res = await Promise.all([usageAPI.getDashboardTrend({ start_date: startDate.value, end_date: endDate.value, granularity: granularity.value as any }), usageAPI.getDashboardModels({ start_date: startDate.value, end_date: endDate.value })]); trendData.value = res[0].trend || []; modelStats.value = res[1].models || [] } catch (error) { console.error('Failed to load charts:', error) } finally { loadingCharts.value = false } }
const loadRecent = async () => { loadingUsage.value = true; try { const res = await usageAPI.getByDateRange(startDate.value, endDate.value); recentUsage.value = res.items.slice(0, 5) } catch (error) { console.error('Failed to load recent usage:', error) } finally { loadingUsage.value = false } }
const loadPlatformQuotas = async () => { try { const data = await getMyPlatformQuotas(); platformQuotas.value = data.platform_quotas ?? [] } catch (error) { console.warn('Failed to load platform quotas:', error); platformQuotas.value = [] } }
const refreshAll = () => { loadStats(); loadCharts(); loadRecent(); loadPlatformQuotas(); if (!authStore.isSimpleMode) void rewards.fetchCards() }

if (preview) watch(() => preview.calls.length, refreshAll)
onMounted(() => { refreshAll() })
</script>
