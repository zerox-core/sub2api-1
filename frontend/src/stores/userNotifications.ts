import i18n from '@/i18n'
import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import userNotificationsAPI, { type UserNotification } from '@/api/userNotifications'
import { extractApiErrorMessage } from '@/utils/apiError'

export const useUserNotificationsStore = defineStore('userNotifications', () => {
  const notifications = ref<UserNotification[]>([])
  const unreadCount = ref(0)
  const loading = ref(false)
  const error = ref('')
  const dismissed = ref(new Set<number>())
  const currentPopup = computed(() => notifications.value.find(item =>
    item.notify_mode === 'popup' && !item.read_at && !dismissed.value.has(item.id) &&
    (!item.expires_at || Date.parse(item.expires_at) > Date.now())
  ) ?? null)

  let session = 0
  let request = 0

  async function fetchNotifications(limit = 30) {
    const current = ++request
    loading.value = true
    error.value = ''
    try {
      const data = await userNotificationsAPI.list(limit)
      if (current !== request) return
      notifications.value = data.notifications ?? []
      // The count includes unread notifications outside the loaded page.
      unreadCount.value = data.unread_count
    } catch (err) {
      if (current === request) error.value = extractApiErrorMessage(err, i18n.global.t('userNotifications.loadError'))
    } finally {
      if (current === request) loading.value = false
    }
  }

  async function markRead(id?: number) {
    const owner = session
    try {
      const result = id === undefined
        ? await userNotificationsAPI.markAllRead()
        : await userNotificationsAPI.markRead(id)
      if (owner !== session) return false
      if (!result.ok) throw new Error(i18n.global.t('userNotifications.readError'))
      const time = new Date().toISOString()
      for (const item of notifications.value) {
        if (!item.read_at && (id === undefined || id === item.id)) {
          item.read_at = time
          unreadCount.value = Math.max(0, unreadCount.value - 1)
        }
      }
      if (id === undefined) unreadCount.value = 0
      if (loading.value) void fetchNotifications()
      return true
    } catch (err) {
      if (owner === session) error.value = extractApiErrorMessage(err, i18n.global.t('userNotifications.readError'))
      return false
    }
  }

  function dismissPopup(id = currentPopup.value?.id) {
    if (id == null) return
    dismissed.value.add(id)
    return markRead(id)
  }

  function reset() {
    session++
    request++
    notifications.value = []
    unreadCount.value = 0
    loading.value = false
    error.value = ''
    dismissed.value.clear()
  }

  return {
    notifications, unreadCount, loading, error, currentPopup, fetchNotifications,
    markAsRead: (id: number) => markRead(id),
    markAllAsRead: () => markRead(),
    dismissPopup, reset
  }
})
