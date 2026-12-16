<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePreviewStore } from '@/mock/store'
import * as portalApi from '@/api/portalEcosystem'
import AssetWidget from '@/components/assets/AssetWidget.vue'
import PortalShell from '@/components/portal/PortalShell.vue'
import CommunityFeed from '@/components/portal/CommunityFeed.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()

const realOnlineNodes = ref(0)
const realAcceptedFriends = ref(0)

onMounted(async () => {
  if (isMock) return
  try {
    const [nodesRes, friendsRes] = await Promise.all([
      portalApi.listPoolNodes(),
      portalApi.listFriends(),
    ])
    realOnlineNodes.value = (nodesRes.nodes ?? []).filter((n) => n.online).length
    realAcceptedFriends.value = (friendsRes.friends ?? []).filter((f) => f.status === 'accepted').length
  } catch {
    // Keep 0 on error
  }
})

const onlineNodeCount = computed(() =>
  isMock ? p.nodeList.filter((n) => n.online).length : realOnlineNodes.value,
)
const onlineFriendCount = computed(() =>
  isMock ? p.contacts.filter((c) => c.online).length : realAcceptedFriends.value,
)
const totalFriendCount = computed(() =>
  isMock ? p.contacts.length : realAcceptedFriends.value,
)
</script>

<template>
  <PortalShell>
    <div class="portal-split community">
      <CommunityFeed />
      <aside class="stack">
        <RouterLink class="surface jump" to="/community-pool">
          <Icon name="server" size="lg" />
          <div>
            <h3>{{ t('assets.pool') }}</h3>
            <p>{{ t('portal.poolInfo', { count: onlineNodeCount }) }}</p>
          </div>
          <Icon name="arrowRight" />
        </RouterLink>
        <AssetWidget kind="market" />
        <button class="surface jump text-left" @click="p.openFriends()">
          <Icon name="users" size="lg" />
          <span>
            <b>{{ t('portal.allFriends') }}</b>
            <small>{{
              t('portal.onlineCount', {
                online: onlineFriendCount,
                total: totalFriendCount,
              })
            }}</small>
          </span>
          <Icon name="arrowRight" />
        </button>
      </aside>
    </div>
  </PortalShell>
</template>
