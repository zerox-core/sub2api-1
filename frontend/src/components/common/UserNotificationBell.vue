<template>
  <div ref="root" class="relative shrink-0" @keydown.esc="open = false; trigger?.focus()">
    <button
      ref="trigger" type="button" class="btn-ghost btn-icon relative h-9 w-9"
      :aria-expanded="open" :aria-label="t('userNotifications.title')" @click="toggle"
    >
      <Icon name="bell" size="md" />
      <span v-if="store.unreadCount" aria-live="polite"
        class="absolute -right-1 -top-1 min-w-4 rounded-full bg-red-500 px-1 text-center text-[10px] font-bold leading-4 text-white">
        {{ store.unreadCount > 99 ? '99+' : store.unreadCount }}
      </span>
    </button>
    <section v-if="open"
      class="fixed inset-x-2 top-16 z-50 overflow-hidden rounded-xl border border-gray-200 bg-white text-sm text-gray-900 shadow-xl dark:border-dark-700 dark:bg-dark-800 dark:text-white sm:absolute sm:inset-x-auto sm:-left-12 sm:top-11 sm:w-80">
      <header class="flex items-center justify-between gap-2 p-4">
        <h2 class="font-semibold">{{ t('userNotifications.title') }}</h2>
        <button v-if="store.unreadCount" class="text-xs text-primary-600 dark:text-primary-400" @click="store.markAllAsRead()">
          {{ t('userNotifications.readAll') }}
        </button>
      </header>
      <div v-if="store.error" role="alert" class="px-4 pb-3 text-red-500">
        {{ store.error }}
        <button class="underline" @click="store.fetchNotifications()">{{ t('rewardCards.retry') }}</button>
      </div>
      <p v-else-if="!store.notifications.length" class="p-5 text-center text-gray-500 dark:text-dark-400">
        {{ store.loading ? t('common.loading') : t('userNotifications.empty') }}
      </p>
      <ul v-if="store.notifications.length" class="max-h-[55vh] divide-y divide-gray-100 overflow-auto dark:divide-dark-700">
        <li v-for="item in store.notifications" :key="item.id">
          <button class="block w-full break-words px-4 py-3 text-left hover:bg-gray-50 dark:hover:bg-dark-700"
            :class="{ 'bg-primary-50 dark:bg-primary-900/20': !item.read_at }" @click="select(item)">
            <span v-if="!item.read_at" class="mr-2 inline-block h-2 w-2 rounded-full bg-primary-500" />
            <strong class="font-medium">{{ item.title }}</strong>
            <span class="mt-1 block whitespace-pre-wrap text-xs text-gray-600 dark:text-dark-300">{{ item.content }}</span>
            <time :datetime="item.created_at" class="mt-1 block text-xs text-gray-500 dark:text-dark-400">
              {{ formatDateTime(item.created_at) }}
            </time>
          </button>
        </li>
      </ul>
      <router-link to="/reward-cards" class="dropdown-item justify-center border-t dark:border-dark-700" @click="open = false">
        <Icon name="gift" size="sm" /> {{ t('rewardCards.title') }}
      </router-link>
    </section>
  </div>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { onClickOutside } from '@vueuse/core'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { UserNotification } from '@/api/userNotifications'
import { useUserNotificationsStore } from '@/stores/userNotifications'
import { formatDateTime } from '@/utils/format'

const { t } = useI18n()
const router = useRouter()
const store = useUserNotificationsStore()
const root = ref<HTMLElement>()
const trigger = ref<HTMLButtonElement>()
const open = ref(false)
onClickOutside(root, () => { open.value = false })

function toggle() {
  open.value = !open.value
  if (open.value && !store.loading) void store.fetchNotifications()
}

function select(item: UserNotification) {
  if (!item.read_at) void store.markAsRead(item.id)
  if (item.event_type === 'reward_card.granted') {
    open.value = false
    void router.push('/reward-cards')
  }
}
</script>
