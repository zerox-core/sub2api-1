<template>
  <div class="console-shell relative min-h-screen" :class="{ 'management-mode': isAdmin }">
    <CosmicBackdrop variant="console" />
    <GlobalTopBar console-mode />
    <AppSidebar />
    <div
      class="relative z-10 min-h-[calc(100dvh-var(--topbar-h))] transition-all duration-300"
      :class="sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-64'"
    >
      <AppHeader />
      <main class="page-wrap"><slot /></main>
    </div>
    <AssetActions v-if="mockApi" />
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import { computed, defineAsyncComponent, onMounted } from 'vue'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import CosmicBackdrop from '@/components/common/CosmicBackdrop.vue'
import GlobalTopBar from './GlobalTopBar.vue'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'

const mockApi = import.meta.env.VITE_MOCK_API === '1'
const AssetActions = defineAsyncComponent(() => import('@/components/assets/AssetActions.vue'))

const appStore = useAppStore()
const authStore = useAuthStore()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.user?.role === 'admin')

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: !mockApi,
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>

<style scoped>
.management-mode :deep(.sidebar-link) {
  padding-block: 0.45rem;
  font-size: 0.8125rem;
}
.management-mode :deep(.sidebar-link-active) {
  box-shadow: inset 3px 0 var(--accent, currentColor);
}
</style>
