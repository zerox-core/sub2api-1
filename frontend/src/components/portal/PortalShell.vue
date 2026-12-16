<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { usePreviewStore } from '@/mock/store'
import { useAuthStore } from '@/stores'
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import Icon from '@/components/icons/Icon.vue'
import CosmicBackdrop from '@/components/common/CosmicBackdrop.vue'
import GlobalTopBar from '@/components/layout/GlobalTopBar.vue'
import AssetActions from '@/components/assets/AssetActions.vue'
import '@/styles/assets.css'

const { t } = useI18n()
const preview = import.meta.env.VITE_MOCK_API === '1' ? usePreviewStore() : null
const auth = useAuthStore()
const route = useRoute()

const links: Record<string, string> = {
  '/portal': 'portal.home',
  '/market': 'assets.market',
  '/community': 'portal.navCommunity',
  '/dashboard': 'portal.navConsole',
}

const backdropVariant = computed<'portal' | 'market'>(() =>
  route.path === '/portal' ? 'portal' : 'market',
)
</script>

<template>
  <div class="asset-ui portal-shell relative" :data-role="preview?.user.role ?? auth.user?.role">
    <CosmicBackdrop :variant="backdropVariant" />
    <GlobalTopBar />
    <main class="page-wrap stack relative z-10">
      <nav
        v-if="route.path !== '/portal'"
        class="portal-crumbs"
        :aria-label="t('portal.breadcrumb')"
      >
        <RouterLink class="link" to="/portal">
          <Icon name="arrowLeft" size="sm" />{{ t('portal.returnHome') }}
        </RouterLink>
        <Icon name="chevronRight" size="xs" />
        <span aria-current="page">{{ t(route.path.startsWith('/market/') ? 'assets.market' : links[route.path] || 'portal.home') }}</span>
      </nav>
      <slot />
    </main>
    <AssetActions v-if="preview" />
  </div>
</template>
