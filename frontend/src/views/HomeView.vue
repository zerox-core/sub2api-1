<template>
  <!-- Custom Home Content: Full Page Mode -->
  <div v-if="hasHomeContent" class="min-h-screen">
    <!-- iframe mode -->
    <iframe
      v-if="isHomeContentUrl"
      :src="homeContent.trim()"
      class="h-screen w-full border-0"
      allowfullscreen
    ></iframe>
    <!-- HTML mode - SECURITY: homeContent is admin-only setting, XSS risk is acceptable -->
    <div v-else v-html="homeContent"></div>
  </div>

  <!-- Compact Home Page -->
  <div
    v-else-if="compactHomeEnabled"
    data-testid="compact-home"
    class="flex min-h-screen flex-col bg-gray-50 text-gray-900 dark:bg-dark-950 dark:text-white"
  >
    <header class="border-b border-gray-200 px-4 py-4 sm:px-6 dark:border-dark-800">
      <nav class="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 sm:gap-4">
        <div class="flex min-w-0 flex-1 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-9 w-9 shrink-0 rounded-lg object-contain"
          />
          <span class="min-w-0 truncate text-base font-semibold">{{ siteName }}</span>
        </div>
        <div class="flex max-w-full shrink-0 flex-wrap items-center justify-end gap-2">
          <LocaleSwitcher />
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg text-gray-500 hover:bg-gray-100 dark:text-dark-400 dark:hover:bg-dark-800"
            :title="t('home.viewDocs')"
          >
            <Icon name="book" size="md" />
          </a>
          <router-link
            v-if="showModelPlazaEntry"
            to="/model-plaza"
            class="flex h-10 shrink-0 items-center gap-1.5 rounded-lg px-2.5 text-sm font-medium text-gray-500 hover:bg-gray-100 hover:text-gray-700 dark:text-dark-400 dark:hover:bg-dark-800 dark:hover:text-white"
            :title="t('nav.modelPlaza')"
          >
            <Icon name="grid" size="md" />
            <span class="hidden sm:inline">{{ t('nav.modelPlaza') }}</span>
          </router-link>
          <ThemeSwitcher />
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="inline-flex min-h-10 shrink-0 items-center justify-center rounded-lg bg-gray-900 px-4 py-2 text-sm font-medium text-white hover:bg-gray-800 dark:bg-white dark:text-gray-900 dark:hover:bg-gray-200"
          >
            {{ isAuthenticated ? t('home.dashboard') : t('home.login') }}
          </router-link>
        </div>
      </nav>
    </header>

    <main class="flex min-w-0 flex-1 items-center justify-center px-4 py-16 sm:px-6">
      <div class="min-w-0 max-w-2xl text-center">
        <img
          :src="siteLogo || '/logo.svg'"
          alt="Logo"
          class="mx-auto mb-6 h-20 w-20 rounded-2xl object-contain"
        />
        <h1 class="[overflow-wrap:anywhere] text-3xl font-bold md:text-4xl">{{ siteName }}</h1>
        <p class="mt-4 whitespace-pre-wrap [overflow-wrap:anywhere] text-base text-gray-600 dark:text-dark-300">{{ siteSubtitle }}</p>
        <router-link
          :to="isAuthenticated ? dashboardPath : '/login'"
          class="mt-8 inline-flex min-h-10 items-center justify-center rounded-lg bg-primary-600 px-5 py-2.5 text-sm font-medium text-white hover:bg-primary-700"
        >
          {{ isAuthenticated ? t('home.goToDashboard') : t('home.login') }}
        </router-link>
      </div>
    </main>

    <footer class="min-w-0 border-t border-gray-200 px-4 py-5 text-center text-sm text-gray-500 [overflow-wrap:anywhere] sm:px-6 dark:border-dark-800 dark:text-dark-400">
      &copy; {{ currentYear }} {{ siteName }}
    </footer>
  </div>

  <!-- Default Home Page: ZeroX Core Editorial Studio -->
  <div
    v-else
    class="flex min-h-screen flex-col bg-[#F7F7F5] text-[#141413] antialiased transition-colors duration-200 selection:bg-[#9E6B1E]/15 dark:bg-[#09090B] dark:text-[#F4F4F2] dark:selection:bg-[#E8C170]/20"
  >
    <!-- Minimal Editorial Header -->
    <header
      class="sticky top-0 z-30 border-b border-black/[0.08] bg-[#F7F7F5]/85 backdrop-blur-md dark:border-white/[0.08] dark:bg-[#09090B]/85"
    >
      <nav class="mx-auto flex h-16 max-w-6xl items-center justify-between gap-4 px-6 sm:px-8">
        <router-link to="/home" class="flex min-w-0 items-center gap-3">
          <img
            :src="siteLogo || '/logo.svg'"
            alt="Logo"
            class="h-7 w-7 shrink-0 rounded-md object-contain"
          />
          <span class="truncate text-[15px] font-medium tracking-[-0.01em]">{{ siteName }}</span>
        </router-link>

        <div class="flex shrink-0 items-center gap-2 sm:gap-3">
          <router-link
            to="/community"
            class="hidden px-2.5 py-1.5 text-[13px] text-[#5C5C57] transition-colors hover:text-[#141413] sm:inline-block dark:text-zinc-400 dark:hover:text-white"
          >
            社区
          </router-link>
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="hidden px-2.5 py-1.5 text-[13px] text-[#5C5C57] transition-colors hover:text-[#141413] sm:inline-block dark:text-zinc-400 dark:hover:text-white"
          >
            {{ t('home.docs') }}
          </a>
          <LocaleSwitcher />
          <ThemeSwitcher />
          <router-link
            :to="isAuthenticated ? '/portal' : '/login'"
            class="ml-1 inline-flex h-8 items-center rounded-full bg-[#141413] px-4 text-[13px] font-medium text-[#F7F7F5] transition-opacity hover:opacity-85 dark:bg-[#F4F4F2] dark:text-[#09090B]"
          >
            {{ isAuthenticated ? '进入空间' : '成员登录' }}
          </router-link>
        </div>
      </nav>
    </header>

    <!-- Main Editorial Canvas -->
    <main class="flex-1">
      <!-- Asymmetric Hero -->
      <section class="mx-auto max-w-6xl px-6 pb-16 pt-16 sm:px-8 sm:pb-24 sm:pt-24">
        <div class="grid grid-cols-1 items-end gap-12 lg:grid-cols-12 lg:gap-10">
          <!-- Left: Brand Manifesto -->
          <div class="lg:col-span-7">
            <p class="font-mono text-[11px] uppercase tracking-[0.2em] text-[#7A7A73] dark:text-zinc-500">
              ZEROX CORE · STUDIO &amp; WORKSPACE
            </p>

            <h1
              class="mt-6 text-[36px] font-medium leading-[1.15] tracking-[-0.03em] text-[#141413] sm:text-[48px] lg:text-[54px] dark:text-[#F4F4F2]"
            >
              安静、专注，<br />
              把时间留给真正重要的创作。
            </h1>

            <p
              class="mt-6 max-w-xl text-[15px] leading-[1.8] text-[#5C5C57] sm:text-[16px] dark:text-zinc-400"
            >
              零核是一座面向深度创作者与研究者的长期数字工作空间。在这里整理灵感、沉淀作品、与同频伙伴协作推进项目，把注意力还给思考本身。
            </p>

            <div class="mt-10 flex flex-wrap items-center gap-6">
              <router-link
                :to="isAuthenticated ? '/portal' : '/login'"
                class="inline-flex h-11 items-center gap-2 rounded-full bg-[#141413] px-7 text-[14px] font-medium text-[#F7F7F5] transition-all hover:opacity-90 active:scale-[0.98] dark:bg-[#F4F4F2] dark:text-[#09090B]"
              >
                <span>{{ isAuthenticated ? '进入工作空间' : '进入空间' }}</span>
                <Icon name="arrowRight" size="xs" :stroke-width="2" />
              </router-link>

              <router-link
                to="/community"
                class="group inline-flex items-center gap-1.5 text-[14px] font-medium text-[#5C5C57] transition-colors hover:text-[#141413] dark:text-zinc-400 dark:hover:text-white"
              >
                <span>浏览社区动态</span>
                <span class="transition-transform group-hover:translate-x-0.5">→</span>
              </router-link>
            </div>
          </div>

          <!-- Right: Quiet Architectural Monolith Card -->
          <div class="lg:col-span-5">
            <div
              class="relative overflow-hidden rounded-2xl border border-black/[0.08] bg-white/70 p-7 dark:border-white/[0.09] dark:bg-[#111114]"
            >
              <!-- Subtle Architectural Concentric Geometry -->
              <svg
                class="pointer-events-none absolute -right-10 -top-10 h-56 w-56 text-[#141413]/[0.05] dark:text-[#E8C170]/[0.07]"
                viewBox="0 0 200 200"
                fill="none"
                aria-hidden="true"
              >
                <circle cx="100" cy="100" r="88" stroke="currentColor" stroke-width="0.8" />
                <circle cx="100" cy="100" r="64" stroke="currentColor" stroke-width="0.8" stroke-dasharray="3 5" />
                <circle cx="100" cy="100" r="40" stroke="currentColor" stroke-width="0.8" />
                <line x1="12" y1="100" x2="188" y2="100" stroke="currentColor" stroke-width="0.6" />
                <line x1="100" y1="12" x2="100" y2="188" stroke="currentColor" stroke-width="0.6" />
              </svg>

              <div class="relative flex items-center justify-between">
                <span class="font-mono text-[11px] uppercase tracking-[0.16em] text-[#7A7A73] dark:text-zinc-500">
                  SPACE STATUS
                </span>
                <span class="inline-flex items-center gap-1.5 font-mono text-[11px] text-[#9E6B1E] dark:text-[#E8C170]">
                  <span class="h-1.5 w-1.5 rounded-full bg-[#9E6B1E] dark:bg-[#E8C170]"></span>
                  ONLINE
                </span>
              </div>

              <div class="relative mt-10 font-mono text-3xl font-normal tracking-tight text-[#141413] sm:text-4xl dark:text-[#F4F4F2]">
                {{ liveClock }}
              </div>
              <div class="relative mt-1.5 font-mono text-xs text-[#7A7A73] dark:text-zinc-500">
                {{ liveDate }}
              </div>

              <div
                class="relative mt-8 grid grid-cols-2 gap-4 border-t border-black/[0.07] pt-5 dark:border-white/[0.08]"
              >
                <div>
                  <div class="font-mono text-[10px] uppercase tracking-[0.14em] text-[#8A8A82] dark:text-zinc-500">
                    EDITION
                  </div>
                  <div class="mt-1 text-[13px] font-medium text-[#141413] dark:text-zinc-200">
                    ZeroX Core
                  </div>
                </div>
                <div>
                  <div class="font-mono text-[10px] uppercase tracking-[0.14em] text-[#8A8A82] dark:text-zinc-500">
                    ACCESS
                  </div>
                  <div class="mt-1 text-[13px] font-medium text-[#141413] dark:text-zinc-200">
                    {{ isAuthenticated ? '成员已验证' : '受邀成员开放' }}
                  </div>
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>

      <!-- Editorial Index: 01 / 02 / 03 Hairline Directory -->
      <section class="mx-auto max-w-6xl px-6 pb-24 sm:px-8">
        <div class="border-t border-black/[0.09] dark:border-white/[0.09]">
          <router-link
            v-for="item in directoryItems"
            :key="item.index"
            :to="item.to"
            class="group grid grid-cols-12 items-baseline gap-4 border-b border-black/[0.08] py-7 transition-colors hover:bg-black/[0.015] dark:border-white/[0.08] dark:hover:bg-white/[0.02]"
          >
            <span
              class="col-span-2 font-mono text-xs tracking-wider text-[#8A8A82] sm:col-span-1 dark:text-zinc-500"
            >
              {{ item.index }}
            </span>
            <h2
              class="col-span-10 text-[18px] font-medium tracking-[-0.015em] text-[#141413] sm:col-span-4 dark:text-[#F4F4F2]"
            >
              {{ item.title }}
            </h2>
            <p
              class="col-span-10 col-start-3 text-[14px] leading-relaxed text-[#5C5C57] sm:col-span-6 sm:col-start-auto dark:text-zinc-400"
            >
              {{ item.desc }}
            </p>
            <span
              class="hidden justify-end font-mono text-sm text-[#8A8A82] transition-all group-hover:translate-x-1 group-hover:text-[#9E6B1E] sm:col-span-1 sm:flex dark:text-zinc-500 dark:group-hover:text-[#E8C170]"
            >
              →
            </span>
          </router-link>
        </div>
      </section>
    </main>

    <!-- Quiet Single-Row Footer -->
    <footer class="border-t border-black/[0.07] px-6 py-7 sm:px-8 dark:border-white/[0.08]">
      <div
        class="mx-auto flex max-w-6xl flex-col items-start justify-between gap-3 text-xs text-[#7A7A73] sm:flex-row sm:items-center dark:text-zinc-500"
      >
        <p class="font-mono">&copy; {{ currentYear }} {{ siteName }} · ZEROX CORE</p>
        <div class="flex items-center gap-6">
          <router-link
            to="/community"
            class="transition-colors hover:text-[#141413] dark:hover:text-zinc-200"
          >
            社区
          </router-link>
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="transition-colors hover:text-[#141413] dark:hover:text-zinc-200"
          >
            {{ t('home.docs') }}
          </a>
          <router-link
            :to="isAuthenticated ? dashboardPath : '/login'"
            class="transition-colors hover:text-[#141413] dark:hover:text-zinc-200"
          >
            {{ isAuthenticated ? '控制台' : '登录' }}
          </router-link>
        </div>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import ThemeSwitcher from '@/components/common/ThemeSwitcher.vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore, useAppStore } from '@/stores'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const { t } = useI18n()

const authStore = useAuthStore()
const appStore = useAppStore()

const siteName = computed(() => {
  const name = (appStore.cachedPublicSettings?.site_name || appStore.siteName || '').trim()
  return name && name !== 'Sub2API' ? name : '零核'
})
const siteLogo = computed(() =>
  sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', {
    allowRelative: true,
    allowDataUrl: true,
  }),
)
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'ZeroX Core')
const docUrl = computed(() => sanitizeUrl(appStore.cachedPublicSettings?.doc_url || appStore.docUrl || ''))
const homeContent = computed(() => appStore.cachedPublicSettings?.home_content || '')
const hasHomeContent = computed(() => homeContent.value.trim().length > 0)
const compactHomeEnabled = computed(() => appStore.cachedPublicSettings?.compact_home_enabled === true)
const modelPlazaEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.modelPlaza))

const isHomeContentUrl = computed(() => {
  const content = homeContent.value.trim()
  return content.startsWith('http://') || content.startsWith('https://')
})

const isAuthenticated = computed(() => authStore.isAuthenticated)
const modelPlazaRequiresAuth = computed(
  () => appStore.cachedPublicSettings?.model_plaza_require_auth === true,
)
const showModelPlazaEntry = computed(
  () => modelPlazaEnabled.value && (isAuthenticated.value || !modelPlazaRequiresAuth.value),
)
const isAdmin = computed(() => authStore.isAdmin)
const dashboardPath = computed(() => (isAdmin.value ? '/admin/dashboard' : '/dashboard'))
const currentYear = computed(() => new Date().getFullYear())

const directoryItems = computed(() => [
  {
    index: '01',
    title: '个人空间',
    desc: '集中整理你的日常任务、灵感笔记与专属工作流，登录后自动恢复上次进度。',
    to: isAuthenticated.value ? '/portal' : '/login',
  },
  {
    index: '02',
    title: '零核社区',
    desc: '与同频的开发者和创作者分享阶段成果、方法笔记与自组协作。',
    to: '/community',
  },
  {
    index: '03',
    title: '内部控制台',
    desc: '面向受邀成员的系统配置与运行概览，保持轻盈、克制、可控。',
    to: isAuthenticated.value ? dashboardPath.value : '/login',
  },
])

const now = ref(new Date())
let clockTimer: number | undefined

const liveClock = computed(() => {
  const d = now.value
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`
})

const liveDate = computed(() => {
  const d = now.value
  const pad = (n: number) => String(n).padStart(2, '0')
  const days = ['SUN', 'MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT']
  return `${d.getFullYear()}.${pad(d.getMonth() + 1)}.${pad(d.getDate())} · ${days[d.getDay()]}`
})

onMounted(() => {
  authStore.checkAuth()
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
  clockTimer = window.setInterval(() => {
    now.value = new Date()
  }, 1000)
})

onUnmounted(() => {
  if (clockTimer !== undefined) {
    window.clearInterval(clockTimer)
  }
})
</script>
