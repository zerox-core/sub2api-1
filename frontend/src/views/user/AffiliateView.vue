<template>
  <AppLayout>
    <div class="space-y-6">
      <div v-if="loading" class="flex justify-center py-12">
        <div
          class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
        ></div>
      </div>

      <template v-else-if="detail">
        <!-- 核心奖励概览卡片 -->
        <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">邀请方奖励</p>
            <p class="mt-2 text-2xl font-semibold text-amber-600 dark:text-amber-400">
              <ETokenEstimateTooltip :etokens="500000">
                50万 <span class="text-sm font-medium">eToken</span>
              </ETokenEstimateTooltip>
              <span class="text-sm font-medium"> / 每 ¥1</span>
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
              永久 GPT 通用奖励卡，按好友首兑金额等比发放，多充多送
            </p>
          </div>

          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">受邀好友首兑福利</p>
            <p class="mt-2 text-2xl font-semibold text-emerald-600 dark:text-emerald-400">
              9 折 <span class="text-sm font-medium">/ 24 小时</span>
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
              首次余额兑换起自动享 0.90× 使用倍率
            </p>
          </div>

          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">{{ t('affiliate.stats.invitedUsers') }}</p>
            <p class="mt-2 text-2xl font-semibold text-gray-900 dark:text-white">
              {{ formatCount(detail.aff_count) }}
            </p>
            <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
              通过你的专属邀请链接注册的好友
            </p>
          </div>

          <div class="card p-5">
            <p class="text-sm text-gray-500 dark:text-dark-400">我的限时折扣</p>
            <template v-if="hasActiveRateDiscount">
              <p class="mt-2 text-2xl font-semibold text-emerald-600 dark:text-emerald-400">
                9 折生效中
              </p>
              <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
                有效期至 {{ formatDateTime(detail.rate_discount_expires_at || '') }}
              </p>
            </template>
            <template v-else-if="detail.first_redeem_eligible">
              <p class="mt-2 text-lg font-semibold text-amber-600 dark:text-amber-400">
                待首次余额兑换
              </p>
              <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
                前往兑换页首兑即自动解锁 24h 9 折
              </p>
            </template>
            <template v-else>
              <p class="mt-2 text-lg font-semibold text-gray-900 dark:text-white">
                暂未生效
              </p>
              <p class="mt-1 text-xs text-gray-400 dark:text-dark-500">
                邀请好友首兑即可获赠 GPT 通用奖励卡
              </p>
            </template>
          </div>
        </div>

        <!-- 专属邀请码与邀请链接 -->
        <div class="card p-6">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('affiliate.title') }}</h3>
              <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
                分享专属邀请链接，好友注册并首次兑换余额码后，双方自动到账奖励。
              </p>
            </div>
            <router-link to="/reward-cards" class="btn btn-secondary btn-sm">
              查看我的奖励卡
            </router-link>
          </div>

          <div class="mt-5 grid gap-4 md:grid-cols-2">
            <div class="space-y-2">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('affiliate.yourCode') }}</p>
              <div class="flex flex-col items-stretch gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900 sm:flex-row sm:items-center">
                <code class="min-w-0 break-all text-sm font-semibold text-gray-900 dark:text-white sm:flex-1 sm:truncate">{{ detail.aff_code }}</code>
                <button class="btn btn-secondary btn-sm w-full sm:w-auto sm:shrink-0" @click="copyCode">
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyCode') }}</span>
                </button>
              </div>
            </div>

            <div class="space-y-2">
              <p class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ t('affiliate.inviteLink') }}</p>
              <div class="flex flex-col items-stretch gap-2 rounded-xl border border-gray-200 bg-gray-50 px-3 py-2 dark:border-dark-700 dark:bg-dark-900 sm:flex-row sm:items-center">
                <code class="min-w-0 break-all text-sm text-gray-700 dark:text-gray-300 sm:flex-1 sm:truncate">{{ inviteLink }}</code>
                <button class="btn btn-primary btn-sm w-full sm:w-auto sm:shrink-0" @click="copyInviteLink">
                  <Icon name="copy" size="sm" />
                  <span>{{ t('affiliate.copyLink') }}</span>
                </button>
              </div>
            </div>
          </div>

          <div class="mt-5 rounded-xl border border-amber-200 bg-amber-50/70 p-4 dark:border-amber-900/40 dark:bg-amber-900/15">
            <p class="text-sm font-medium text-amber-900 dark:text-amber-200">活动规则说明</p>
            <ul class="mt-2 space-y-1.5 text-sm text-amber-800 dark:text-amber-300/90">
              <li>1. 好友通过你的专属邀请链接注册后，系统自动绑定邀请关系，首次前往「兑换」页使用余额兑换码时会自动注入邀请码（仅生效一次）。</li>
              <li>
                2. 好友首次余额兑换成功后，你将自动获赠一张永久有效的 <strong>GPT 通用奖励卡</strong>（全平台 gpt-* 模型可用），按首兑金额等比发放：每 ¥1 赠
                <ETokenEstimateTooltip :etokens="500000"><strong>50万 eToken</strong></ETokenEstimateTooltip>
                （例如首兑 ¥10 赠
                <ETokenEstimateTooltip :etokens="5000000"><strong>5M eToken</strong></ETokenEstimateTooltip>
                ，多充多送、上不封顶）。
              </li>
              <li>3. 好友本人同时自动获得自首兑起 <strong>24 小时限时 9 折（0.90×）</strong>使用倍率优惠；获得的奖励卡可在「奖励卡」页面直接查看和使用。</li>
            </ul>
          </div>
        </div>

        <!-- 历史兼容：仅当存在旧返利余额时展示转入余额卡片 -->
        <div v-if="detail.aff_quota > 0" class="card p-6">
          <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('affiliate.transfer.title') }}</h3>
              <p class="mt-1 text-sm text-gray-500 dark:text-dark-400">
                当前有历史可转入返利余额 {{ formatCurrency(detail.aff_quota) }}，可一键转入账户余额。
              </p>
            </div>
            <button
              class="btn btn-primary"
              :disabled="transferring || detail.aff_quota <= 0"
              @click="transferQuota"
            >
              <Icon v-if="transferring" name="refresh" size="sm" class="animate-spin" />
              <Icon v-else name="dollar" size="sm" />
              <span>{{ transferring ? t('affiliate.transfer.transferring') : t('affiliate.transfer.button') }}</span>
            </button>
          </div>
        </div>

        <!-- 受邀好友列表 -->
        <div class="card p-6">
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">{{ t('affiliate.invitees.title') }}</h3>
          <div v-if="detail.invitees.length === 0" class="mt-4 rounded-xl border border-dashed border-gray-300 p-6 text-center text-sm text-gray-500 dark:border-dark-700 dark:text-dark-400">
            {{ t('affiliate.invitees.empty') }}
          </div>
          <div v-else class="mt-4 overflow-x-auto">
            <table class="w-full min-w-[560px] text-left text-sm">
              <thead>
                <tr class="border-b border-gray-200 text-gray-500 dark:border-dark-700 dark:text-dark-400">
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.email') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.username') }}</th>
                  <th class="px-3 py-2 font-medium">{{ t('affiliate.invitees.columns.joinedAt') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in detail.invitees"
                  :key="item.user_id"
                  class="border-b border-gray-100 last:border-b-0 dark:border-dark-800"
                >
                  <td class="px-3 py-3 text-gray-900 dark:text-white">{{ item.email || '-' }}</td>
                  <td class="px-3 py-3 text-gray-700 dark:text-gray-300">{{ item.username || '-' }}</td>
                  <td class="px-3 py-3 text-gray-700 dark:text-gray-300">{{ formatDateTime(item.created_at) || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import ETokenEstimateTooltip from '@/components/common/ETokenEstimateTooltip.vue'
import Icon from '@/components/icons/Icon.vue'
import userAPI from '@/api/user'
import type { UserAffiliateDetail } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { formatCurrency, formatDateTime } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()

const loading = ref(true)
const transferring = ref(false)
const detail = ref<UserAffiliateDetail | null>(null)

const inviteLink = computed(() => {
  if (!detail.value) return ''
  if (typeof window === 'undefined') return `/register?aff=${encodeURIComponent(detail.value.aff_code)}`
  return `${window.location.origin}/register?aff=${encodeURIComponent(detail.value.aff_code)}`
})

const hasActiveRateDiscount = computed(() => {
  const mult = detail.value?.rate_discount_multiplier
  const expiresAt = detail.value?.rate_discount_expires_at
  if (!mult || mult <= 0 || mult >= 1 || !expiresAt) return false
  return new Date(expiresAt).getTime() > Date.now()
})

function formatCount(value: number): string {
  return value.toLocaleString()
}

async function loadAffiliateDetail(silent = false): Promise<void> {
  if (!silent) {
    loading.value = true
  }
  try {
    detail.value = await userAPI.getAffiliateDetail()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.loadFailed')))
  } finally {
    if (!silent) {
      loading.value = false
    }
  }
}

async function copyCode(): Promise<void> {
  if (!detail.value?.aff_code) return
  await copyToClipboard(detail.value.aff_code, t('affiliate.codeCopied'))
}

async function copyInviteLink(): Promise<void> {
  if (!inviteLink.value) return
  await copyToClipboard(inviteLink.value, t('affiliate.linkCopied'))
}

async function transferQuota(): Promise<void> {
  if (!detail.value || detail.value.aff_quota <= 0 || transferring.value) return
  transferring.value = true
  try {
    const resp = await userAPI.transferAffiliateQuota()
    appStore.showSuccess(t('affiliate.transfer.success', { amount: formatCurrency(resp.transferred_quota) }))
    await Promise.all([
      loadAffiliateDetail(true),
      authStore.refreshUser().catch(() => undefined),
    ])
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.transferFailed')))
  } finally {
    transferring.value = false
  }
}

onMounted(() => {
  void loadAffiliateDetail()
})
</script>
