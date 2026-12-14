<script setup lang="ts">
import { RouterView, useRouter, useRoute } from 'vue-router'
import { computed, ref, onMounted, onBeforeUnmount, watch } from 'vue'
import Toast from '@/components/common/Toast.vue'
import NavigationProgress from '@/components/common/NavigationProgress.vue'
import AdminComplianceDialog from '@/components/admin/AdminComplianceDialog.vue'
import { resolveRouteDocumentTitle } from '@/router/title'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import RewardCardClaimModal from '@/components/rewards/RewardCardClaimModal.vue'
import { useRewardCardsStore } from '@/stores/rewardCards'
import { useUserNotificationsStore } from '@/stores/userNotifications'
import type { UserNotification } from '@/api/userNotifications'
import AnnouncementPopup from '@/components/common/AnnouncementPopup.vue'
import { useAppStore, useAuthStore, useSubscriptionStore, useAnnouncementStore, useAdminComplianceStore, useAdminSettingsStore } from '@/stores'
import { getSetupStatus } from '@/api/setup'
import { updateFavicon } from '@/utils/branding'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { resolveSiteBillingMode } from '@/utils/siteBillingMode'

const router = useRouter()
const route = useRoute()
const appStore = useAppStore()
const authStore = useAuthStore()
const subscriptionStore = useSubscriptionStore()
const announcementStore = useAnnouncementStore()
const adminComplianceStore = useAdminComplianceStore()
const adminSettingsStore = useAdminSettingsStore()

const { t } = useI18n()
const notifications = useUserNotificationsStore()
const rewards = useRewardCardsStore()
const popup = ref<UserNotification | null>(null)
const sessionUser = computed(() => authStore.isAuthenticated ? authStore.user?.id : undefined)

function refreshNotifications() {
  if (sessionUser.value && !notifications.loading) void notifications.fetchNotifications()
}

// Personal notifications have their own refresh cycle, independent of announcement throttling.
watch(sessionUser, (id, _, onCleanup) => {
  popup.value = null
  notifications.reset()
  rewards.reset()
  if (!id) return
  refreshNotifications()
  const timer = window.setInterval(() => {
    if (document.visibilityState === 'visible') refreshNotifications()
  }, 60_000)
  onCleanup(() => window.clearInterval(timer))
}, { immediate: true })

// Keep the displayed notification stable across polling and the claim success animation.
watch(
  () => notifications.currentPopup?.id,
  () => {
    if (notifications.currentPopup?.event_type === 'reward_card.granted') void rewards.fetchCards()
  }
)
watch(
  () => {
    if (!sessionUser.value || adminComplianceStore.shouldShow || announcementStore.currentPopup ||
        popup.value || rewards.claimTarget || rewards.loading) return null
    return notifications.currentPopup
  },
  item => {
    if (!item) return
    popup.value = item
    if (item.event_type === 'reward_card.granted') {
      rewards.claimTarget = rewards.pendingCards.find(card => card.id === item.metadata?.card_id) ?? null
    }
  }
)

function closePopup() {
  if (popup.value) void notifications.dismissPopup(popup.value.id)
  popup.value = null
  rewards.claimTarget = null
}

function openRewards() {
  void router.push('/reward-cards')
}

function updateDocumentTitle() {
  const customMenuItems = [
    ...(appStore.cachedPublicSettings?.custom_menu_items ?? []),
    ...(authStore.isAdmin ? adminSettingsStore.customMenuItems : []),
  ]
  document.title = resolveRouteDocumentTitle(route, appStore.siteName, customMenuItems, {
    billingMode: resolveSiteBillingMode(appStore.cachedPublicSettings),
  })
}

// Watch for site settings changes and update favicon/title
watch(
  () => appStore.siteLogo,
  (newLogo) => {
    if (newLogo) {
      updateFavicon(newLogo)
    }
  },
  { immediate: true }
)

watch(
  [
    () => route.fullPath,
    () => route.meta.title,
    () => route.meta.titleKey,
    () => appStore.siteName,
    () => appStore.cachedPublicSettings?.custom_menu_items,
    () => appStore.cachedPublicSettings?.subscription_enabled,
    () => appStore.cachedPublicSettings?.payment_balance_disabled,
    () => authStore.isAdmin,
    () => adminSettingsStore.customMenuItems,
  ],
  updateDocumentTitle,
  { deep: true }
)

// Watch for authentication state and manage subscription data + announcements
function onVisibilityChange() {
  if (document.visibilityState === 'visible' && authStore.isAuthenticated) {
    announcementStore.fetchAnnouncements()
    refreshNotifications()
  }
}

function onAdminComplianceRequired(event: Event) {
  const detail = (event as CustomEvent<Record<string, string>>).detail || {}
  adminComplianceStore.requireAcknowledgement(detail)
}

// 订阅功能开关（opt-out）。关闭后不再预加载/轮询订阅接口；开关在登录后才到达时补启动，反向则清空。
const subscriptionFeatureEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))

function startSubscriptionSync() {
  subscriptionStore.fetchActiveSubscriptions().catch((error) => {
    console.error('Failed to preload subscriptions:', error)
  })
  subscriptionStore.startPolling()
}

watch(subscriptionFeatureEnabled, (enabled) => {
  if (!authStore.isAuthenticated) return
  if (enabled) {
    startSubscriptionSync()
  } else {
    subscriptionStore.clear()
  }
})

watch(
  () => authStore.isAuthenticated,
  (isAuthenticated, oldValue) => {
    if (isAuthenticated) {
      if (authStore.isAdmin) {
        adminComplianceStore.fetchStatus().catch((error) => {
          console.error('Failed to fetch admin compliance status:', error)
        })
      }

      // User logged in: preload subscriptions and start polling (skipped when the
      // subscription feature is switched off; see the flag watcher below)
      if (subscriptionFeatureEnabled.value) {
        startSubscriptionSync()
      }

      // Announcements: new login vs page refresh restore
      if (oldValue === false) {
        // New login: delay 3s then force fetch
        setTimeout(() => announcementStore.fetchAnnouncements(true), 3000)
      } else {
        // Page refresh restore (oldValue was undefined)
        announcementStore.fetchAnnouncements()
      }

      // Register visibility change listener
      document.addEventListener('visibilitychange', onVisibilityChange)
    } else {
      // User logged out: clear data and stop polling
      subscriptionStore.clear()
      announcementStore.reset()
      adminComplianceStore.reset()
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  },
  { immediate: true }
)

// Route change trigger (throttled by store)
router.afterEach(() => {
  if (authStore.isAuthenticated) {
    announcementStore.fetchAnnouncements()
    refreshNotifications()
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.removeEventListener('admin-compliance-required', onAdminComplianceRequired)
})

onMounted(async () => {
  window.addEventListener('admin-compliance-required', onAdminComplianceRequired)

  // Check if setup is needed
  try {
    const status = await getSetupStatus()
    if (status.needs_setup && route.path !== '/setup') {
      router.replace('/setup')
      return
    }
  } catch {
    // If setup endpoint fails, assume normal mode and continue
  }

  // Load public settings into appStore (will be cached for other components)
  await appStore.fetchPublicSettings()

  // Re-resolve document title now that site settings are available
  updateDocumentTitle()
})
</script>

<template>
  <NavigationProgress />
  <RouterView />
  <Toast />
  <AnnouncementPopup v-if="!popup && !rewards.claimTarget" />
  <RewardCardClaimModal
    v-if="rewards.claimTarget" :key="rewards.claimTarget.id"
    :show="true" :card="rewards.claimTarget" @close="closePopup" @saved="openRewards"
  />
  <BaseDialog v-else-if="popup" :show="true" :title="popup.title" width="narrow" @close="closePopup">
    <p class="whitespace-pre-wrap break-words text-sm text-gray-700 dark:text-dark-200">{{ popup.content }}</p>
    <template #footer>
      <button class="btn btn-secondary" @click="closePopup">{{ t('common.close') }}</button>
      <button v-if="popup.event_type === 'reward_card.granted'" class="btn btn-primary" @click="openRewards(); closePopup()">
        {{ t('rewardCards.title') }}
      </button>
    </template>
  </BaseDialog>
  <AdminComplianceDialog />
</template>
