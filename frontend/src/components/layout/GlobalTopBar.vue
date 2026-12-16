<template>
  <header class="global-bar" @keydown.esc="closeMenus">
    <div class="global-bar-inner">
      <!-- Left: Mobile Sidebar Toggle (Console) + Brand + Persistent 4-Space Tabs -->
      <div class="global-bar-left">
        <button
          v-if="consoleMode"
          type="button"
          class="btn-ghost btn-icon lg:hidden"
          :aria-label="t('common.toggleMenu')"
          @click="toggleMobileSidebar"
        >
          <Icon name="menu" size="md" />
        </button>

        <RouterLink class="global-brand" to="/portal" :aria-label="siteName">
          <img :src="siteLogo || '/logo.svg'" alt="" width="28" height="28" />
          <span>{{ siteName }}</span>
        </RouterLink>

        <div class="space-nav-wrap" @focusout="closeNav">
          <button
            type="button"
            class="space-nav-toggle"
            :aria-expanded="navOpen"
            :aria-label="t('common.toggleMenu')"
            @click="navOpen = !navOpen"
          >
            <Icon name="grid" size="sm" />
          </button>
          <nav ref="spaceNavRef" class="space-nav relative" :class="{ open: navOpen }" aria-label="Primary Spaces">
            <span
              v-if="pillStyle.width"
              class="space-nav-pill"
              :style="pillStyle"
              aria-hidden="true"
            />
            <RouterLink
              v-for="space in spaces"
              :key="space.key"
              :to="space.to"
              :data-space-key="space.key"
              :class="{ 'space-active': space.active }"
              @click="onSpaceClick($event, space.key)"
            >
              {{ t(space.labelKey) }}
            </RouterLink>
          </nav>
        </div>
      </div>

      <!-- Right: Search + Balance/Friends/Theme/Role + Locale + (Console) Bells & User Menu -->
      <div class="global-bar-right bar-actions">
        <CommandSearch compact :collapsed="false" :personal="pages" :management="[]" />
        <PortalTools v-if="preview" :console-mode="consoleMode" />
        <ThemeSwitcher v-else />
        <LocaleSwitcher />

        <template v-if="user && (consoleMode || !preview)">
          <span v-if="!preview" class="hidden text-sm tabular-nums xl:inline">{{ paidBalance }}</span>
          <AnnouncementBell v-if="consoleMode" />
          <UserNotificationBell v-if="consoleMode" />

          <div class="relative" ref="dropdownRef">
            <button
              type="button"
              class="flex items-center gap-2 rounded-full p-1 transition-colors hover:bg-black/5 dark:hover:bg-white/10"
              :aria-label="t('common.userMenu')"
              @click="dropdownOpen = !dropdownOpen"
            >
              <div
                class="flex h-8 w-8 items-center justify-center overflow-hidden rounded-full text-xs font-semibold shadow-sm"
                style="background: var(--cta); color: var(--cta-text);"
              >
                <img
                  v-if="avatarUrl"
                  :src="avatarUrl"
                  :alt="displayName"
                  class="h-full w-full object-cover"
                />
                <span v-else>{{ userInitials }}</span>
              </div>
              <span v-if="!preview" class="hidden max-w-32 truncate text-sm 2xl:inline">{{ displayName }} · {{ user.role }}</span>
              <Icon name="chevronDown" size="xs" class="user-chevron hidden text-gray-400 md:block" />
            </button>

            <transition name="dropdown">
              <div v-if="dropdownOpen" class="dropdown right-0 mt-2 w-56">
                <div class="border-b border-gray-100 px-4 py-3 dark:border-dark-700">
                  <div class="text-sm font-medium text-gray-900 dark:text-white">
                    {{ displayName }}
                  </div>
                  <div class="truncate text-xs text-gray-500 dark:text-dark-400">{{ user.email }}</div>
                  <div v-if="!preview" class="text-xs">{{ user.role }} · {{ t('assets.paid') }} {{ paidBalance }}</div>
                </div>

                <div class="py-1">
                  <router-link to="/profile" class="dropdown-item" @click="dropdownOpen = false">
                    <Icon name="user" size="sm" />
                    {{ t('nav.profile') }}
                  </router-link>
                  <router-link to="/keys" class="dropdown-item" @click="dropdownOpen = false">
                    <Icon name="key" size="sm" />
                    {{ t('nav.apiKeys') }}
                  </router-link>
                </div>

                <div v-if="contactInfo" class="border-t border-gray-100 px-4 py-2.5 dark:border-dark-700">
                  <div class="text-xs text-gray-500 dark:text-gray-400">
                    {{ t('common.contactSupport') }}: <span class="font-medium text-gray-700 dark:text-gray-300">{{ contactInfo }}</span>
                  </div>
                </div>

                <div v-if="showOnboardingButton" class="border-t border-gray-100 py-1 dark:border-dark-700">
                  <button type="button" class="dropdown-item w-full" @click="handleReplayGuide">
                    {{ t('onboarding.restartTour') }}
                  </button>
                </div>

                <div class="border-t border-gray-100 py-1 dark:border-dark-700">
                  <button
                    type="button"
                    class="dropdown-item w-full text-red-600 hover:bg-red-50 dark:text-red-400 dark:hover:bg-red-900/20"
                    @click="handleLogout"
                  >
                    {{ t('nav.logout') }}
                  </button>
                </div>
              </div>
            </transition>
          </div>
        </template>
      </div>
    </div>
  </header>
</template>

<script setup lang="ts">
import '@/styles/assets.css'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useAppStore, useAuthStore, useOnboardingStore } from '@/stores'
import { usePreviewStore } from '@/mock/store'
import { sanitizeUrl } from '@/utils/url'
import Icon from '@/components/icons/Icon.vue'
import CommandSearch from '@/components/layout/CommandSearch.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import ThemeSwitcher from '@/components/common/ThemeSwitcher.vue'
import PortalTools from '@/components/portal/PortalTools.vue'
import AnnouncementBell from '@/components/common/AnnouncementBell.vue'
import UserNotificationBell from '@/components/common/UserNotificationBell.vue'

const props = withDefaults(
  defineProps<{
    consoleMode?: boolean
  }>(),
  {
    consoleMode: false,
  },
)

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const onboardingStore = useOnboardingStore()
const preview = import.meta.env.VITE_MOCK_API === '1' ? usePreviewStore() : null

const navOpen = ref(false)
const dropdownOpen = ref(false)
const dropdownRef = ref<HTMLElement | null>(null)
const spaceNavRef = ref<HTMLElement | null>(null)
const pillStyle = ref<{ transform: string; width: string }>({ transform: 'translateX(0px)', width: '' })

function syncNavPill() {
  const nav = spaceNavRef.value
  if (!nav) return
  const activeEl = nav.querySelector<HTMLElement>('a.space-active')
  if (!activeEl) {
    pillStyle.value = { transform: 'translateX(0px)', width: '' }
    return
  }
  pillStyle.value = {
    transform: `translateX(${activeEl.offsetLeft - 3}px)`,
    width: `${activeEl.offsetWidth}px`,
  }
}

const user = computed(() => authStore.user)
const isAdmin = computed(() => authStore.isAdmin || preview?.user.role === 'admin')
const siteName = computed(() => appStore.siteName || 'Sub2API')
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo || '', { allowRelative: true, allowDataUrl: true }))
const contactInfo = computed(() => appStore.contactInfo)
const avatarUrl = computed(() => user.value?.avatar_url?.trim() || '')
const displayName = computed(() => user.value?.username || user.value?.email?.split('@')[0] || '')
const userInitials = computed(() => {
  const src = user.value?.username || user.value?.email?.split('@')[0] || 'U'
  return src.substring(0, 2).toUpperCase()
})
const showOnboardingButton = computed(() => !authStore.isSimpleMode && user.value?.role === 'admin')

const paidBalance = computed(() => '$' + (user.value?.balance ?? 0).toFixed(2))
const consolePath = computed(() => (isAdmin.value ? '/admin/dashboard' : '/dashboard'))

const spaces = computed(() => {
  const onPortal = !props.consoleMode && route.path === '/portal'
  const inPortalCommunity = onPortal && preview?.portalSection === 'community'
  return [
    {
      key: 'portal',
      to: '/portal',
      labelKey: 'portal.home',
      active: onPortal && !inPortalCommunity,
    },
    {
      key: 'market',
      to: '/market',
      labelKey: 'assets.market',
      active: !props.consoleMode && route.path.startsWith('/market'),
    },
    {
      key: 'community',
      to: preview ? '/portal#community' : '/community',
      labelKey: 'portal.navCommunity',
      active: (!props.consoleMode && route.path.startsWith('/community')) || inPortalCommunity,
    },
    {
      key: 'console',
      to: consolePath.value,
      labelKey: 'portal.navConsole',
      active: props.consoleMode,
    },
  ]
})

function onSpaceClick(event: MouseEvent, key: string) {
  navOpen.value = false
  if (preview && route.path === '/portal') {
    if (key === 'portal' || key === 'community') {
      event.preventDefault()
      window.dispatchEvent(new CustomEvent('portal:navigate', { detail: key }))
    }
  }
}

const pages = computed(() =>
  router
    .getRoutes()
    .filter((r) => r.meta.requiresAuth && !r.path.includes(':') && !r.redirect)
    .map((r) => ({
      path: r.path,
      label: r.meta.titleKey ? t(String(r.meta.titleKey)) : String(r.meta.title ?? r.name),
    })),
)

function toggleMobileSidebar() {
  appStore.toggleMobileSidebar()
}

function closeNav(event: FocusEvent) {
  if (!(event.currentTarget as HTMLElement).contains(event.relatedTarget as Node | null)) {
    navOpen.value = false
  }
}

function closeMenus() {
  navOpen.value = false
  dropdownOpen.value = false
}

function handleReplayGuide() {
  dropdownOpen.value = false
  onboardingStore.replay()
}

async function handleLogout() {
  dropdownOpen.value = false
  try {
    await authStore.logout()
  } catch (error) {
    console.error('Logout error:', error)
  }
  await router.push('/login')
}

function handleClickOutside(event: MouseEvent) {
  if (dropdownRef.value && !dropdownRef.value.contains(event.target as Node)) {
    dropdownOpen.value = false
  }
}

watch(
  () => [route.fullPath, preview?.portalSection, props.consoleMode],
  () => {
    void nextTick(syncNavPill)
  },
)

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
  window.addEventListener('resize', syncNavPill)
  void nextTick(syncNavPill)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', handleClickOutside)
  window.removeEventListener('resize', syncNavPill)
})
</script>

<style scoped>
.dropdown-enter-active,
.dropdown-leave-active {
  transition: all 0.18s ease;
}
.dropdown-enter-from,
.dropdown-leave-to {
  opacity: 0;
  transform: scale(0.95) translateY(-4px);
}
</style>
