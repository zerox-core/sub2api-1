<template>
  <div
    class="auth-shell relative flex min-h-screen items-center justify-center overflow-hidden bg-[#050609] px-4 py-8 text-zinc-100 sm:px-6 sm:py-12"
  >
    <!-- 宇宙星空深色背景（纯白微光点，呼吸微闪） -->
    <CosmicBackground />

    <!-- 柔和香槟金与冷白环境光层 -->
    <div
      class="pointer-events-none absolute inset-0 z-[1]"
      style="
        background:
          radial-gradient(760px 420px at 18% 12%, rgba(242, 201, 120, 0.11), transparent 68%),
          radial-gradient(620px 380px at 84% 88%, rgba(242, 201, 120, 0.06), transparent 72%),
          radial-gradient(480px 320px at 50% 0%, rgba(255, 255, 255, 0.03), transparent 70%);
      "
    />

    <!-- Main Architectural Auth Shell -->
    <div class="relative z-10 w-full max-w-[440px] lg:max-w-[940px]">
      <!-- Mobile Brand Header (< lg) -->
      <div class="mb-6 flex flex-col items-center text-center lg:hidden">
        <div
          class="relative mb-3.5 flex h-14 w-14 items-center justify-center overflow-hidden rounded-2xl border border-amber-200/20 bg-[#0A0D14] p-1 shadow-[0_14px_34px_-10px_rgba(0,0,0,0.9),0_0_24px_-6px_rgba(242,201,120,0.25)]"
        >
          <img
            :src="siteLogo || '/logo.svg'"
            :alt="siteName"
            class="h-full w-full rounded-[12px] object-contain"
          />
        </div>
        <div class="flex items-center gap-2">
          <h1 class="text-xl font-semibold tracking-tight text-white">
            {{ siteName }}
          </h1>
          <span
            v-if="showBrandBadge"
            class="rounded-full border border-amber-300/25 bg-amber-300/[0.09] px-2 py-0.5 text-[10px] font-medium tracking-wider text-[#F2C978]"
          >
            ZeroX Core
          </span>
        </div>
        <p v-if="siteSubtitle" class="mt-1 text-xs text-zinc-400">
          {{ siteSubtitle }}
        </p>
      </div>

      <!-- Unified Split-Panel Obsidian Frame -->
      <div
        class="auth-frame relative grid overflow-hidden rounded-[26px] border border-white/[0.09] bg-[#090C12]/82 shadow-[0_32px_96px_-24px_rgba(0,0,0,0.92),inset_0_1px_0_rgba(255,255,255,0.08)] backdrop-blur-2xl lg:grid-cols-[1.06fr_1fr]"
      >
        <!-- 顶部贯穿细微香槟金高光线 -->
        <div
          class="pointer-events-none absolute inset-x-12 top-0 z-20 h-px bg-gradient-to-r from-transparent via-amber-200/45 to-transparent"
        />

        <!-- Left Panel: Editorial Brand Showcase (Desktop) -->
        <aside
          class="auth-brand-panel relative hidden flex-col justify-between overflow-hidden p-10 lg:flex"
        >
          <!-- 细微建筑网格纹理 -->
          <div class="auth-grid-overlay pointer-events-none absolute inset-0" />
          <!-- 左上柔和金光晕 -->
          <div
            class="pointer-events-none absolute -left-24 -top-24 h-72 w-72 rounded-full bg-amber-300/[0.09] blur-3xl"
          />

          <!-- Top: Real Brand Logo + Identity -->
          <div class="relative z-10">
            <div class="flex items-center gap-3.5">
              <div
                class="relative flex h-12 w-12 shrink-0 items-center justify-center overflow-hidden rounded-[15px] border border-amber-200/25 bg-[#07090E] p-0.5 shadow-[0_10px_28px_-8px_rgba(0,0,0,0.9),0_0_24px_-6px_rgba(242,201,120,0.28)]"
              >
                <img
                  :src="siteLogo || '/logo.svg'"
                  :alt="siteName"
                  class="h-full w-full rounded-[12px] object-contain"
                />
              </div>
              <div class="min-w-0">
                <div class="flex items-center gap-2">
                  <span class="truncate text-lg font-semibold tracking-tight text-white">
                    {{ siteName }}
                  </span>
                  <span
                    v-if="showBrandBadge"
                    class="shrink-0 rounded-full border border-amber-300/25 bg-amber-300/[0.09] px-2 py-0.5 text-[10px] font-medium tracking-wider text-[#F2C978]"
                  >
                    ZeroX Core
                  </span>
                </div>
                <p v-if="siteSubtitle" class="mt-0.5 truncate text-xs text-zinc-400">
                  {{ siteSubtitle }}
                </p>
              </div>
            </div>

            <!-- Editorial Headline (Aligned with HomeView) -->
            <div class="mt-10">
              <p
                class="inline-flex items-center gap-2 font-mono text-[11px] font-medium uppercase tracking-[0.2em] text-[#E9C170]/90"
              >
                <span class="h-1.5 w-1.5 rounded-full bg-[#F2C978]" />
                ZEROX CORE · STUDIO &amp; WORKSPACE
              </p>
              <h2 class="mt-3 text-[27px] font-semibold leading-[1.28] tracking-tight text-white">
                安静、专注，<br />
                <span
                  class="bg-gradient-to-r from-[#F9E2AE] via-[#F2C978] to-[#D6A347] bg-clip-text text-transparent"
                >
                  把时间留给真正重要的创作
                </span>
              </h2>
              <p class="mt-3 max-w-[34ch] text-[13px] leading-relaxed text-zinc-400">
                面向深度创作者与研究者的长期数字工作空间，整理灵感、沉淀作品，把注意力还给思考本身。
              </p>
            </div>

            <!-- 3 Quiet Workspace Index Cards -->
            <div class="mt-8 space-y-2.5">
              <div
                class="flex items-center gap-3.5 rounded-2xl border border-white/[0.06] bg-white/[0.025] px-4 py-3 backdrop-blur-md"
              >
                <div
                  class="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border border-amber-200/15 bg-amber-300/[0.07] font-mono text-[11px] font-medium text-[#F2C978]"
                >
                  01
                </div>
                <div class="min-w-0">
                  <div class="text-[13px] font-medium text-zinc-100">个人空间</div>
                  <div class="text-[11px] text-zinc-500">日常任务、灵感笔记与专属工作流自动衔接</div>
                </div>
              </div>

              <div
                class="flex items-center gap-3.5 rounded-2xl border border-white/[0.06] bg-white/[0.025] px-4 py-3 backdrop-blur-md"
              >
                <div
                  class="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border border-amber-200/15 bg-amber-300/[0.07] font-mono text-[11px] font-medium text-[#F2C978]"
                >
                  02
                </div>
                <div class="min-w-0">
                  <div class="text-[13px] font-medium text-zinc-100">零核社区</div>
                  <div class="text-[11px] text-zinc-500">与同频创作者分享阶段成果、方法笔记与协作</div>
                </div>
              </div>

              <div
                class="flex items-center gap-3.5 rounded-2xl border border-white/[0.06] bg-white/[0.025] px-4 py-3 backdrop-blur-md"
              >
                <div
                  class="flex h-8 w-8 shrink-0 items-center justify-center rounded-xl border border-amber-200/15 bg-amber-300/[0.07] font-mono text-[11px] font-medium text-[#F2C978]"
                >
                  03
                </div>
                <div class="min-w-0">
                  <div class="text-[13px] font-medium text-zinc-100">成员工作台</div>
                  <div class="text-[11px] text-zinc-500">受邀成员专属配置与运行概览，轻盈可控</div>
                </div>
              </div>
            </div>
          </div>

          <!-- Bottom: Status & Copyright -->
          <div
            class="relative z-10 mt-9 flex items-center justify-between border-t border-white/[0.06] pt-5 text-[11px] text-zinc-500"
          >
            <div class="inline-flex items-center gap-2 font-mono text-zinc-400">
              <span class="relative flex h-2 w-2">
                <span
                  class="absolute inline-flex h-full w-full animate-ping rounded-full bg-emerald-400 opacity-50"
                />
                <span class="relative inline-flex h-2 w-2 rounded-full bg-emerald-400" />
              </span>
              SPACE ONLINE
            </div>
            <span>&copy; {{ currentYear }} {{ siteName }}</span>
          </div>
        </aside>

        <!-- Right Panel: Interactive Auth Card -->
        <section
          class="auth-card relative flex flex-col justify-between bg-[#0C1018]/92 p-7 sm:p-9 lg:border-l lg:border-white/[0.07] lg:p-10"
        >
          <div class="my-auto">
            <slot />
          </div>

          <!-- Integrated Footer Slot -->
          <div
            v-if="$slots.footer"
            class="mt-7 border-t border-white/[0.06] pt-5 text-center text-[13px] text-zinc-400"
          >
            <slot name="footer" />
          </div>
        </section>
      </div>

      <!-- Mobile Copyright -->
      <div class="mt-6 text-center text-[11px] tracking-wider text-zinc-600 lg:hidden">
        &copy; {{ currentYear }} {{ siteName }}
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useAppStore } from '@/stores'
import { sanitizeUrl } from '@/utils/url'
import CosmicBackground from '@/components/common/CosmicBackground.vue'

const appStore = useAppStore()

const siteName = computed(() => {
  const name = (appStore.cachedPublicSettings?.site_name || appStore.siteName || '').trim()
  return name && name !== 'Sub2API' ? name : 'ZeroX Core'
})
const showBrandBadge = computed(() => !siteName.value.toLowerCase().includes('zerox'))
const siteSubtitle = computed(() => appStore.cachedPublicSettings?.site_subtitle || 'Studio & Workspace')
const siteLogo = computed(() =>
  sanitizeUrl(appStore.cachedPublicSettings?.site_logo || appStore.siteLogo || '', {
    allowRelative: true,
    allowDataUrl: true
  })
)
const currentYear = computed(() => new Date().getFullYear())

onMounted(() => {
  if (!appStore.publicSettingsLoaded) {
    appStore.fetchPublicSettings()
  }
})
</script>

<style scoped>
.auth-brand-panel {
  background: linear-gradient(160deg, rgba(16, 20, 30, 0.94) 0%, rgba(8, 10, 16, 0.96) 100%);
}

.auth-grid-overlay {
  background-image:
    linear-gradient(to right, rgba(255, 255, 255, 0.03) 1px, transparent 1px),
    linear-gradient(to bottom, rgba(255, 255, 255, 0.03) 1px, transparent 1px);
  background-size: 32px 32px;
  mask-image: radial-gradient(ellipse 85% 75% at 30% 25%, black 35%, transparent 100%);
}

.auth-card :deep(.input-label) {
  display: block;
  margin-bottom: 0.45rem;
  font-size: 0.78rem;
  font-weight: 500;
  letter-spacing: 0.015em;
  color: rgb(212 212 216);
}

.auth-card :deep(.input) {
  height: 2.85rem;
  border-radius: 0.8rem;
  border: 1px solid rgba(255, 255, 255, 0.09);
  background-color: rgba(255, 255, 255, 0.035);
  color: rgb(244 244 245);
  font-size: 0.875rem;
  box-shadow: inset 0 1px 2px rgba(0, 0, 0, 0.35);
  transition: border-color 180ms ease, background-color 180ms ease, box-shadow 180ms ease;
}

.auth-card :deep(.input::placeholder) {
  color: rgb(113 113 122);
}

.auth-card :deep(.input:hover:not(:disabled)) {
  border-color: rgba(255, 255, 255, 0.17);
  background-color: rgba(255, 255, 255, 0.05);
}

.auth-card :deep(.input:focus) {
  border-color: rgba(242, 201, 120, 0.58);
  background-color: rgba(255, 255, 255, 0.06);
  box-shadow:
    inset 0 1px 2px rgba(0, 0, 0, 0.25),
    0 0 0 3px rgba(242, 201, 120, 0.14);
  outline: none;
}

.auth-card :deep(.btn-primary) {
  height: 2.85rem;
  border-radius: 0.8rem;
  border: 1px solid rgba(255, 236, 190, 0.4);
  background: linear-gradient(180deg, #f7d996 0%, #e4b454 100%);
  color: #111318;
  font-weight: 600;
  font-size: 0.9rem;
  letter-spacing: 0.015em;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.5),
    0 12px 28px -10px rgba(235, 190, 96, 0.48);
  transition: transform 160ms ease, filter 160ms ease, box-shadow 160ms ease;
}

.auth-card :deep(.btn-primary:hover:not(:disabled)) {
  filter: brightness(1.04);
  transform: translateY(-1px);
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.58),
    0 16px 32px -10px rgba(235, 190, 96, 0.6);
}

.auth-card :deep(.btn-primary:active:not(:disabled)) {
  transform: translateY(0);
}

.auth-card :deep(.btn-secondary) {
  height: 2.7rem;
  border-radius: 0.8rem;
  border: 1px solid rgba(255, 255, 255, 0.1);
  background-color: rgba(255, 255, 255, 0.04);
  color: rgb(228 228 231);
  font-weight: 500;
}

.auth-card :deep(.btn-secondary:hover:not(:disabled)) {
  border-color: rgba(255, 255, 255, 0.18);
  background-color: rgba(255, 255, 255, 0.075);
}
</style>
