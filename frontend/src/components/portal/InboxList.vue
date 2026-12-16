<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePreviewStore } from '@/mock/store'
import { usePortalSocial } from '@/composables/usePortalSocial'
import TransferRow from './TransferRow.vue'
import { person } from '@/mock/community'

const { t } = useI18n()
const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const social = usePortalSocial()

onMounted(() => {
  if (!isMock) void social.refresh()
})
</script>

<template>
  <div class="inbox">
    <template v-if="isMock">
      <TransferRow v-for="item in p.incoming" :key="item.id" :item="item" />
      <div v-for="id in p.requests" :key="id" class="req-row">
        <span class="req-avatar">{{ person(id)?.name?.[0] }}</span>
        <div class="min-w-0 flex-1">
          <b class="block truncate text-[13px] font-medium text-[var(--text)]">{{ person(id)?.name }}</b>
          <small class="text-[11px] text-[var(--muted)]">请求加你为好友 · #{{ id }}</small>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <button type="button" class="req-ghost" @click="p.resolveRequest(id, false)">
            {{ t('portal.ignore') }}
          </button>
          <button type="button" class="req-accept" @click="p.resolveRequest(id, true)">
            {{ t('portal.approve') }}
          </button>
        </div>
      </div>
    </template>

    <template v-else>
      <TransferRow v-for="tr in social.incomingPendingTransfers.value" :key="tr.id" :real-item="tr" />
      <div v-for="req in social.incomingFriendRequests.value" :key="req.id" class="req-row">
        <span class="req-avatar">{{ (req.friend_name || 'U')[0] }}</span>
        <div class="min-w-0 flex-1">
          <b class="block truncate text-[13px] font-medium text-[var(--text)]">
            {{ req.friend_name || `用户 #${req.friend_id}` }}
          </b>
          <small class="text-[11px] text-[var(--muted)]">
            请求加你为好友 · #{{ req.friend_id }} · {{ req.email_mask }}
          </small>
        </div>
        <div class="flex shrink-0 items-center gap-1">
          <button type="button" class="req-ghost" @click="social.respondFriendRequest(req.id, false)">
            {{ t('portal.ignore') }}
          </button>
          <button type="button" class="req-accept" @click="social.respondFriendRequest(req.id, true)">
            {{ t('portal.approve') }}
          </button>
        </div>
      </div>
    </template>
  </div>
</template>

<style scoped>
.req-row {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 10px;
  border-radius: 10px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.req-avatar {
  width: 32px;
  height: 32px;
  border-radius: 999px;
  display: grid;
  place-items: center;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--accent);
  background: var(--tint);
  flex: none;
}

.req-accept {
  padding: 4px 10px;
  border-radius: 7px;
  font-size: 12px;
  font-weight: 600;
  color: var(--accent);
  background: var(--tint);
  border: 1px solid var(--line-strong);
  transition: background 0.18s ease, color 0.18s ease;
}

.req-accept:hover {
  background: var(--cta);
  color: var(--cta-text);
}

.req-ghost {
  padding: 4px 8px;
  border-radius: 7px;
  font-size: 12px;
  color: var(--muted);
  transition: color 0.18s ease, background 0.18s ease;
}

.req-ghost:hover {
  color: var(--text);
  background: var(--surface);
}
</style>
