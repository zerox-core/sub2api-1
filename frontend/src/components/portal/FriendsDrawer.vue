<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePreviewStore, series, money } from '@/mock/store'
import { usePortalSocial } from '@/composables/usePortalSocial'
import { findPerson, masked, person } from '@/mock/community'
import InboxList from './InboxList.vue'
import TransferRow from './TransferRow.vue'
import Sheet from '@/components/assets/AssetSheet.vue'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const social = usePortalSocial()

const activeTab = ref<'friends' | 'gifts'>('friends')
const query = ref('')
const addingFriend = ref(false)
const found = computed(() => (isMock ? findPerson(query.value) : null))

onMounted(() => {
  if (!isMock) {
    void social.refresh(true)
    if (p.peer) void social.loadDM(p.peer)
  }
})

const friendContacts = computed(() => {
  if (isMock) {
    return p.contacts.map((f) => ({
      id: f.id,
      name: f.name,
      emailMask: masked(f.email),
      online: f.online,
    }))
  }
  return social.acceptedFriends.value.map((f) => ({
    id: f.friend_id,
    name: f.friend_name || `用户 #${f.friend_id}`,
    emailMask: f.email_mask,
    online: true,
  }))
})

const chat = computed(() => {
  if (!p.peer) return null
  if (isMock) {
    const foundPeer = person(p.peer)
    return foundPeer
      ? { id: foundPeer.id, name: foundPeer.name, emailMask: masked(foundPeer.email), online: foundPeer.online }
      : null
  }
  const f = friendContacts.value.find((item) => item.id === p.peer)
  if (f) return f
  return { id: p.peer, name: `用户 #${p.peer}`, emailMask: '', online: false }
})

const text = ref('')
const showOfferPicker = ref(false)
const offers = computed(() => (isMock ? series.flatMap((_, sku) => p.book(sku)) : []))
const listing = ref(0)

const mockHistory = computed(() =>
  p.messages
    .filter((m) => m.peer === p.peer)
    .map((m) => ({ ...m, item: p.transfers.find((tr) => tr.id === m.transferId) })),
)

const realHistory = computed(() => {
  if (!p.peer) return []
  const list = social.dmByPeer.value[p.peer] ?? []
  return list.map((m) => ({
    id: m.id,
    incoming: m.from_user_id !== social.myUserId.value,
    text: m.body,
    msgType: m.msg_type,
    refId: m.ref_id,
    realTransfer:
      m.msg_type === 'transfer_card' && m.ref_id
        ? social.transfers.value.find((tr) => tr.id === m.ref_id)
        : undefined,
  }))
})

const log = ref<HTMLElement>()
watch(
  [mockHistory, realHistory, chat],
  () => {
    if (log.value) log.value.scrollTop = log.value.scrollHeight
  },
  { flush: 'post' },
)

watch(
  () => p.peer,
  (peerId) => {
    text.value = ''
    listing.value = 0
    showOfferPicker.value = false
    if (!isMock && peerId) void social.loadDM(peerId)
  },
)

async function addRealFriend() {
  if (!query.value.trim() || addingFriend.value) return
  addingFriend.value = true
  const ok = await social.sendFriendRequest(query.value.trim())
  addingFriend.value = false
  if (ok) query.value = ''
}

async function send() {
  if (!chat.value) return
  if (isMock) {
    const ask = offers.value.find((a) => a.id === listing.value)
    if (!text.value.trim() && !ask) return
    p.send(chat.value.id, {
      text: text.value.trim() || undefined,
      link: ask && { sku: ask.sku, listing: ask.id },
    })
    text.value = ''
    listing.value = 0
    showOfferPicker.value = false
    return
  }

  const body = text.value.trim()
  if (!body) return
  const ok = await social.sendDM(chat.value.id, { body, msg_type: 'text' })
  if (ok) text.value = ''
}

function lastSnippet(peerId: number): string {
  if (isMock) {
    const list = p.messages.filter((m) => m.peer === peerId)
    const last = list[list.length - 1]
    if (!last) return ''
    if (last.transferId) return '发送了一份奖励卡赠礼'
    if (last.link) return `分享了 ${series[last.link.sku].name} 挂单`
    return last.text ?? ''
  }
  const list = social.dmByPeer.value[peerId] ?? []
  const last = list[list.length - 1]
  if (!last) return ''
  if (last.msg_type === 'transfer_card') return '发送了一份奖励卡赠礼'
  return last.body || ''
}

const pendingCount = computed(() => (isMock ? p.pendingCount : social.pendingCount.value))
const transferCount = computed(() => (isMock ? p.transfers.length : social.transfers.value.length))
const pendingOutgoingCount = computed(() => {
  if (isMock) return p.transfers.filter((tr) => tr.from === p.user.id && tr.state === 'pending').length
  return social.transfers.value.filter(
    (tr) => tr.from_user_id === social.myUserId.value && tr.status === 'pending',
  ).length
})
</script>

<template>
  <Sheet
    drawer
    :title="chat?.name ?? '好友与赠礼'"
    :can-back="!!chat"
    back-label="好友"
    @back="p.openFriends()"
    @close="p.drawer = false"
  >
    <!-- 1. Chat & Gift Conversation View -->
    <div v-if="chat" class="chat-shell">
      <div class="chat-peer-strip">
        <div class="flex min-w-0 items-center gap-2.5">
          <span class="avatar-circle" :class="{ online: chat.online }">
            {{ chat.name[0] }}
          </span>
          <div class="min-w-0">
            <div class="flex items-center gap-1.5 text-xs">
              <span :class="chat.online ? 'text-[var(--green)]' : 'text-[var(--muted)]'">
                {{ chat.online ? '在线' : '离线' }}
              </span>
              <span class="text-[var(--muted)]">
                · #{{ chat.id }}<template v-if="chat.emailMask"> · {{ chat.emailMask }}</template>
              </span>
            </div>
          </div>
        </div>

        <button
          type="button"
          class="ghost-gift-pill"
          @click="p.startTransfer(chat.id)"
        >
          <Icon name="gift" size="xs" />赠卡
        </button>
      </div>

      <div ref="log" class="chat-log" role="log">
        <template v-if="isMock">
          <div
            v-for="(msg, i) in mockHistory"
            :key="i"
            class="chat-item"
            :class="{ mine: !msg.incoming, 'is-gift': !!msg.item }"
          >
            <TransferRow v-if="msg.item" :item="msg.item" />
            <div v-else class="chat-bubble" :class="{ mine: !msg.incoming }">
              <p v-if="msg.text">{{ msg.text }}</p>
              <RouterLink
                v-if="msg.link"
                class="offer-link"
                :to="{ path: '/market', query: msg.link }"
                @click="p.drawer = false"
              >
                <span>{{ series[msg.link.sku].name }} · #{{ msg.link.listing }}</span>
                <Icon name="arrowRight" size="xs" />
              </RouterLink>
            </div>
          </div>
          <p v-if="!mockHistory.length" class="py-12 text-center text-xs text-[var(--muted)]">
            和 {{ chat.name }} 打个招呼，或点右上角送出一张奖励卡
          </p>
        </template>

        <template v-else>
          <div
            v-for="msg in realHistory"
            :key="msg.id"
            class="chat-item"
            :class="{ mine: !msg.incoming, 'is-gift': !!msg.realTransfer }"
          >
            <TransferRow v-if="msg.realTransfer" :real-item="msg.realTransfer" />
            <div v-else class="chat-bubble" :class="{ mine: !msg.incoming }">
              <p v-if="msg.text">{{ msg.text }}</p>
            </div>
          </div>
          <p v-if="!realHistory.length" class="py-12 text-center text-xs text-[var(--muted)]">
            和 {{ chat.name }} 打个招呼，或点右上角送出一张奖励卡
          </p>
        </template>
      </div>

      <form class="chat-composer" @submit.prevent="send">
        <Transition name="picker-slide">
          <div v-if="isMock && showOfferPicker" class="offer-picker-bar">
            <select v-model="listing" :aria-label="t('portal.link')">
              <option :value="0">选择要分享的市场挂单…</option>
              <option v-for="ask in offers" :key="ask.id" :value="ask.id">
                {{ series[ask.sku].name }} · {{ ask.seller }} · {{ money(ask.price) }} (#{{ ask.id }})
              </option>
            </select>
          </div>
        </Transition>

        <div class="composer-row">
          <button
            v-if="isMock"
            type="button"
            class="composer-icon-btn"
            :class="{ active: showOfferPicker || listing > 0 }"
            title="附带市场挂单"
            @click="showOfferPicker = !showOfferPicker"
          >
            <Icon name="chart" size="sm" />
          </button>

          <button
            type="button"
            class="composer-icon-btn"
            title="赠送奖励卡"
            @click="p.startTransfer(chat.id)"
          >
            <Icon name="gift" size="sm" />
          </button>

          <input
            v-model="text"
            class="composer-input"
            maxlength="500"
            :placeholder="`发消息给 ${chat.name}…`"
          />

          <button
            type="submit"
            class="primary composer-send-btn"
            :disabled="!text.trim() && !listing"
          >
            发送
          </button>
        </div>
      </form>
    </div>

    <!-- 2. Friends & Gift Records View -->
    <div v-else class="friends-shell">
      <div class="drawer-tabs" role="tablist">
        <button
          type="button"
          class="drawer-tab"
          :class="{ active: activeTab === 'friends' }"
          @click="activeTab = 'friends'"
        >
          好友 <span class="tab-count">{{ friendContacts.length }}</span>
        </button>
        <button
          type="button"
          class="drawer-tab"
          :class="{ active: activeTab === 'gifts' }"
          @click="activeTab = 'gifts'"
        >
          赠礼记录 <span class="tab-count">{{ transferCount }}</span>
          <span v-if="pendingOutgoingCount" class="tab-dot" />
        </button>
      </div>

      <template v-if="activeTab === 'friends'">
        <form class="search-field" @submit.prevent="!isMock && addRealFriend()">
          <Icon name="search" size="xs" />
          <input
            v-model.trim="query"
            :placeholder="isMock ? '搜索或输入 ID / 邮箱添加好友（如 1006）' : '输入用户 ID 或邮箱发送好友申请'"
            aria-label="添加好友"
          />
          <button
            v-if="!isMock && query"
            type="submit"
            class="ghost-gift-pill"
            :disabled="addingFriend"
          >
            {{ addingFriend ? '发送中…' : '+ 添加' }}
          </button>
        </form>

        <div v-if="isMock && found" class="found-strip">
          <span class="avatar-circle sm" :class="{ online: found.online }">{{ found.name[0] }}</span>
          <div class="min-w-0 flex-1">
            <b class="block truncate text-[13px] font-medium">{{ found.name }} · #{{ found.id }}</b>
            <small class="text-[11px] text-[var(--muted)]">{{ masked(found.email) }}</small>
          </div>
          <button
            type="button"
            class="ghost-gift-pill"
            :disabled="p.friends.includes(found.id)"
            @click="p.addFriend(found.id)"
          >
            {{ p.friends.includes(found.id) ? '已是好友' : '+ 添加' }}
          </button>
        </div>
        <p v-else-if="isMock && query" class="px-1 text-xs text-[var(--muted)]">未找到对应用户</p>

        <InboxList v-if="pendingCount" />

        <div class="friend-list-clean">
          <div
            v-for="friend in friendContacts"
            :key="friend.id"
            class="friend-item"
            @click="p.openFriends(friend.id)"
          >
            <span class="avatar-circle" :class="{ online: friend.online }">
              {{ friend.name[0] }}
            </span>

            <div class="min-w-0 flex-1">
              <div class="flex items-center gap-2">
                <b class="truncate text-[13.5px] font-medium text-[var(--text)]">{{ friend.name }}</b>
                <span class="text-[11px] text-[var(--muted)]">
                  {{ friend.online ? '在线' : '离线' }}
                </span>
              </div>
              <p class="truncate text-[12px] text-[var(--muted)]">
                {{ lastSnippet(friend.id) || friend.emailMask }}
              </p>
            </div>

            <button
              type="button"
              class="row-gift-icon"
              :title="`向 ${friend.name} 赠送奖励卡`"
              @click.stop="p.startTransfer(friend.id)"
            >
              <Icon name="gift" size="sm" />
            </button>
            <Icon name="chevronRight" size="xs" class="row-chevron" />
          </div>

          <p v-if="!friendContacts.length" class="py-10 text-center text-xs text-[var(--muted)]">
            还没有好友，可在上方输入对方 ID 或邮箱添加
          </p>
        </div>

        <button type="button" class="primary mt-auto w-full" @click="p.startTransfer()">
          <Icon name="gift" size="sm" />赠送奖励卡（免密）
        </button>
      </template>

      <template v-else>
        <div class="gift-history-list">
          <template v-if="isMock">
            <TransferRow v-for="tr in p.transfers" :key="tr.id" :item="tr" />
          </template>
          <template v-else>
            <TransferRow v-for="tr in social.transfers.value" :key="tr.id" :real-item="tr" />
          </template>
          <p v-if="!transferCount" class="py-12 text-center text-xs text-[var(--muted)]">
            还没有赠礼记录
          </p>
        </div>
      </template>
    </div>
  </Sheet>
</template>

<style scoped>
.chat-shell,
.friends-shell {
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: calc(100dvh - 102px);
  min-height: 420px;
}

.drawer-tabs {
  display: flex;
  align-items: center;
  gap: 18px;
  border-bottom: 1px solid var(--line);
  flex: none;
}

.drawer-tab {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 2px 10px;
  font-size: 13px;
  font-weight: 500;
  color: var(--muted);
  border-bottom: 2px solid transparent;
  margin-bottom: -1px;
  transition: color 0.2s var(--ease), border-color 0.2s var(--ease);
}

.drawer-tab.active {
  color: var(--text);
  font-weight: 600;
  border-bottom-color: var(--accent);
}

.tab-count {
  font-size: 11px;
  color: var(--muted);
}

.tab-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--accent);
}

.search-field {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 11px;
  min-height: 36px;
  border-radius: 10px;
  background: var(--surface-2);
  border: 1px solid var(--line);
  color: var(--muted);
  flex: none;
  transition: border-color 0.2s var(--ease);
}

.search-field:focus-within {
  border-color: var(--line-strong);
}

.search-field input {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: 13px;
  color: var(--text);
}

.search-field input:focus {
  outline: none;
}

.avatar-circle {
  position: relative;
  width: 36px;
  height: 36px;
  border-radius: 999px;
  display: grid;
  place-items: center;
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
  background: var(--surface-2);
  border: 1px solid var(--line);
  flex: none;
}

.avatar-circle.sm {
  width: 32px;
  height: 32px;
  font-size: 12px;
}

.avatar-circle.online::after {
  content: '';
  position: absolute;
  right: 0;
  bottom: 0;
  width: 9px;
  height: 9px;
  border-radius: 999px;
  background: var(--green);
  border: 2px solid var(--surface-solid);
}

.found-strip {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 10px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

/* Clean Borderless Friend List */
.friend-list-clean {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  margin-inline: -8px;
}

.friend-item {
  display: flex;
  align-items: center;
  gap: 11px;
  padding: 10px 10px;
  border-radius: 11px;
  cursor: pointer;
  transition: background 0.18s var(--ease);
}

.friend-item + .friend-item {
  border-top: 1px solid color-mix(in srgb, var(--line) 65%, transparent);
}

.friend-item:hover {
  background: var(--surface-2);
}

.row-gift-icon {
  width: 32px;
  height: 32px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  color: var(--muted);
  background: transparent;
  flex: none;
  transition: color 0.18s ease, background 0.18s ease;
}

.row-gift-icon:hover {
  color: var(--accent);
  background: var(--tint);
}

.row-chevron {
  color: var(--muted);
  opacity: 0.45;
  flex: none;
  transition: transform 0.18s ease, opacity 0.18s ease;
}

.friend-item:hover .row-chevron {
  opacity: 0.9;
  transform: translateX(2px);
}

.ghost-gift-pill {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 11px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent);
  background: var(--tint);
  border: 1px solid var(--line-strong);
  flex: none;
  transition: background 0.18s ease, color 0.18s ease;
}

.ghost-gift-pill:hover {
  background: var(--cta);
  color: var(--cta-text);
}

/* Chat View */
.chat-peer-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--line);
  flex: none;
}

.chat-log {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 4px 2px;
}

.chat-item {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
}

.chat-item.mine {
  align-items: flex-end;
}

.chat-item.is-gift {
  align-items: stretch;
}

.chat-bubble {
  max-width: 84%;
  padding: 9px 13px;
  border-radius: 14px 14px 14px 4px;
  background: var(--surface-2);
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--text);
  overflow-wrap: anywhere;
  display: grid;
  gap: 6px;
}

.chat-bubble.mine {
  border-radius: 14px 14px 4px 14px;
  background: var(--tint);
}

.offer-link {
  display: inline-flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 6px 10px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent);
  background: var(--surface);
  border: 1px solid var(--line-strong);
}

.chat-composer {
  flex: none;
  display: grid;
  gap: 8px;
  padding-top: 10px;
  border-top: 1px solid var(--line);
}

.offer-picker-bar select {
  width: 100%;
  font-size: 12.5px;
  min-height: 34px;
}

.composer-row {
  display: flex;
  align-items: center;
  gap: 7px;
}

.composer-icon-btn {
  width: 34px;
  height: 34px;
  border-radius: 9px;
  display: grid;
  place-items: center;
  flex: none;
  color: var(--muted);
  background: transparent;
  transition: color 0.18s ease, background 0.18s ease;
}

.composer-icon-btn:hover,
.composer-icon-btn.active {
  color: var(--accent);
  background: var(--tint);
}

.composer-input {
  flex: 1 1 auto;
  min-width: 0;
  min-height: 36px;
  border-radius: 10px;
  padding: 6px 12px;
  font-size: 13px;
}

.composer-send-btn {
  min-height: 36px;
  padding: 6px 14px;
  font-size: 13px;
  flex: none;
}

.gift-history-list {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding-right: 2px;
}

.picker-slide-enter-active,
.picker-slide-leave-active {
  transition: opacity 0.2s var(--ease), transform 0.2s var(--ease);
}

.picker-slide-enter-from,
.picker-slide-leave-to {
  opacity: 0;
  transform: translateY(6px);
}
</style>
