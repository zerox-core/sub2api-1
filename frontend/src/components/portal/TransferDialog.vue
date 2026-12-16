<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { usePreviewStore, series, number } from '@/mock/store'
import { usePortalSocial } from '@/composables/usePortalSocial'
import { findPerson, masked } from '@/mock/community'
import Sheet from '@/components/assets/AssetSheet.vue'
import Icon from '@/components/icons/Icon.vue'

const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const social = usePortalSocial()

const query = ref(String(p.draft?.recipient ?? ''))
const selected = ref<number[]>(p.draft?.card ? [p.draft.card] : [])
const note = ref('')
const error = ref('')
const submitting = ref(false)

onMounted(() => {
  if (!isMock) void social.refresh(true)
})

const friendChips = computed(() => {
  if (isMock) {
    return p.contacts.map((f) => ({ id: f.id, name: f.name, emailMask: masked(f.email), online: f.online }))
  }
  return social.acceptedFriends.value.map((f) => ({
    id: f.friend_id,
    name: f.friend_name || `用户 #${f.friend_id}`,
    emailMask: f.email_mask,
    online: true,
  }))
})

const recipient = computed(() => {
  if (isMock) {
    const found = findPerson(query.value)
    return found ? { id: found.id, name: found.name, emailMask: masked(found.email), online: found.online } : null
  }
  const q = query.value.trim()
  if (!q) return null
  const byFriend = friendChips.value.find(
    (f) => String(f.id) === q || f.name.toLowerCase() === q.toLowerCase() || f.emailMask.toLowerCase() === q.toLowerCase(),
  )
  if (byFriend) return byFriend
  const numericId = Number(q)
  if (Number.isInteger(numericId) && numericId > 0 && numericId !== social.myUserId.value) {
    return { id: numericId, name: `用户 #${numericId}`, emailMask: '直发用户 ID', online: false }
  }
  return null
})

const sealedItems = computed(() => {
  if (isMock) {
    return p.sealed.map((c) => ({
      id: c.id,
      badge: series[c.sku].displayLabel,
      name: series[c.sku].name,
      quotaText: series[c.sku].units ? number(series[c.sku].units) + ' eToken' : '周消费重置',
      code: c.code,
    }))
  }
  return social.sealedCards.value.map((c) => ({
    id: c.id,
    badge: c.display_label || 'ZeroX Core',
    name: c.title,
    quotaText: c.total_units > 0 ? number(Math.round(c.total_units / 10)) + ' eToken' : '权益卡',
    code: c.card_code || `#${c.id}`,
  }))
})

const selectedCards = computed(() => sealedItems.value.filter((c) => selected.value.includes(c.id)))

function toggleCard(id: number) {
  if (selected.value.includes(id)) {
    selected.value = selected.value.filter((item) => item !== id)
  } else {
    selected.value = [...selected.value, id]
  }
}

async function submit() {
  if (!recipient.value || !selected.value.length || submitting.value) return
  if (isMock) {
    error.value = p.transfer(selected.value, recipient.value.id, note.value)
    if (error.value) return
    p.notify(`已免密赠送 ${selected.value.length} 张奖励卡给 ${recipient.value.name}，等待对方点击接收`)
    p.openFriends(recipient.value.id)
    p.draft = undefined
    return
  }

  submitting.value = true
  error.value = ''
  const created = await social.createTransfer({
    to_user_id: recipient.value.id,
    card_ids: selected.value,
    note: note.value.trim(),
  })
  submitting.value = false
  if (!created) return
  p.openFriends(recipient.value.id)
  p.draft = undefined
}
</script>

<template>
  <Sheet
    can-back
    title="赠送奖励卡"
    back-label="返回"
    @back="p.draft = undefined"
    @close="p.draft = undefined"
  >
    <form class="gift-form" @submit.prevent="submit">
      <section class="gift-section">
        <div class="section-label">
          <span>赠送给</span>
          <small>{{ isMock ? '支持输入用户 ID 或注册邮箱，也可直接点选好友' : '点选好友，或直接输入对方数字用户 ID' }}</small>
        </div>

        <input
          v-model.trim="query"
          required
          :placeholder="isMock ? '输入好友 ID 或邮箱，例如 1002 / xiahe@example.test' : '输入对方用户 ID 或点选下方好友'"
        />

        <div v-if="friendChips.length" class="friend-chips">
          <button
            v-for="friend in friendChips"
            :key="friend.id"
            type="button"
            class="friend-chip"
            :class="{ active: recipient?.id === friend.id }"
            @click="query = String(friend.id)"
          >
            <span class="chip-dot" :class="{ on: friend.online }" />
            <span>{{ friend.name }}</span>
          </button>
        </div>

        <div v-if="recipient" class="recipient-preview">
          <span class="profile-mark" :class="{ online: recipient.online }">
            {{ recipient.name[0] }}
          </span>
          <div class="min-w-0 flex-1">
            <b class="block truncate text-sm">{{ recipient.name }} · #{{ recipient.id }}</b>
            <small class="text-xs text-[var(--muted)]">{{ recipient.emailMask }}</small>
          </div>
          <span class="tag">已核对</span>
        </div>
        <p v-else-if="query" class="text-xs text-[var(--red)]">未找到对应用户，请检查用户 ID</p>
      </section>

      <section class="gift-section">
        <div class="section-label">
          <span>选择封存奖励卡</span>
          <small>已选 {{ selected.length }} / {{ sealedItems.length }} 张</small>
        </div>

        <div v-if="sealedItems.length" class="card-picker-grid">
          <button
            v-for="card in sealedItems"
            :key="card.id"
            type="button"
            class="pick-card"
            :class="{ selected: selected.includes(card.id) }"
            @click="toggleCard(card.id)"
          >
            <div class="pick-card-top">
              <span class="pick-badge">{{ card.badge }}</span>
              <span class="pick-check" :class="{ on: selected.includes(card.id) }">
                <Icon v-if="selected.includes(card.id)" name="check" size="xs" />
              </span>
            </div>
            <b class="pick-name">{{ card.name }}</b>
            <div class="pick-bottom">
              <span class="pick-quota">{{ card.quotaText }}</span>
              <span class="pick-code">{{ card.code }}</span>
            </div>
          </button>
        </div>
        <p v-else class="py-4 text-center text-xs text-[var(--muted)]">
          暂无可赠送的封存卡，可先前往交易市场购入或等待发放
        </p>
      </section>

      <section class="gift-section">
        <div class="section-label">
          <span>赠礼附言（选填）</span>
          <small>将显示在对方的赠礼卡片封面上</small>
        </div>
        <input
          v-model="note"
          type="text"
          maxlength="80"
          placeholder="例如：这张先拿去用，记得点击接收～"
        />
      </section>

      <div v-if="recipient && selectedCards.length" class="envelope-preview">
        <div class="ep-top">
          <span>赠予 {{ recipient.name }}</span>
          <span class="ep-tag">免密直发 · 24h 自动退回</span>
        </div>
        <div class="ep-center">
          <span class="ep-seal"><Icon name="gift" size="sm" /></span>
          <div class="min-w-0">
            <b class="block truncate text-sm text-[#ffe8ba]">
              {{ selectedCards.map((c) => c.name).join('、') }}
            </b>
            <small v-if="note.trim()" class="block truncate text-[11px] text-[#ffe2aa]/75">
              “{{ note.trim() }}”
            </small>
            <small v-else class="block text-[11px] text-[#ffe2aa]/65">
              对方点击火漆印即可 3D 拆封接收
            </small>
          </div>
        </div>
      </div>

      <p class="rule-hint">
        <Icon name="clock" size="xs" />
        <span>免密发起赠送，对方点击「确认接收」即到账；24 小时未接收自动退回，发出后也可随时手动退还。</span>
      </p>

      <button
        type="submit"
        class="primary w-full"
        :disabled="!recipient || !selected.length || submitting"
      >
        <Icon name="gift" size="sm" />
        {{ submitting ? '发送中…' : `确认赠送${selected.length ? `（${selected.length} 张）` : ''}` }}
      </button>
    </form>
  </Sheet>
</template>

<style scoped>
.gift-form {
  display: grid;
  gap: 16px;
}

.gift-section {
  display: grid;
  gap: 8px;
}

.section-label {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  font-size: 13px;
  font-weight: 600;
  color: var(--text);
}

.section-label small {
  font-size: 11px;
  font-weight: 400;
  color: var(--muted);
}

.friend-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
}

.friend-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 12px;
  border-radius: 999px;
  font-size: 12px;
  color: var(--text);
  background: var(--surface-2);
  border: 1px solid var(--line);
  transition: border-color 0.2s var(--ease), background 0.2s var(--ease), color 0.2s var(--ease);
}

.friend-chip:hover {
  border-color: var(--line-strong);
}

.friend-chip.active {
  color: var(--accent);
  background: var(--tint);
  border-color: var(--accent);
}

.chip-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--muted);
}

.chip-dot.on {
  background: var(--green);
}

.recipient-preview {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 9px 12px;
  border-radius: 12px;
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.card-picker-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 9px;
  max-height: 230px;
  overflow-y: auto;
  padding-right: 2px;
}

.pick-card {
  text-align: left;
  padding: 10px 11px;
  border-radius: 13px;
  background: linear-gradient(145deg, #161823 0%, #0d0f16 100%);
  border: 1px solid rgba(255, 255, 255, 0.12);
  color: #f5f5f7;
  display: grid;
  gap: 6px;
  transition: transform 0.2s var(--ease), border-color 0.2s var(--ease), box-shadow 0.2s var(--ease);
}

.pick-card:hover {
  transform: translateY(-1px);
  border-color: rgba(245, 199, 107, 0.45);
}

.pick-card.selected {
  border-color: #f5c76b;
  box-shadow: 0 0 0 1px #f5c76b, 0 8px 20px rgba(245, 199, 107, 0.14);
}

.pick-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.pick-badge {
  font-size: 10px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  padding: 1px 6px;
  border-radius: 5px;
  background: rgba(255, 255, 255, 0.12);
  color: #fde6a8;
}

.pick-check {
  width: 18px;
  height: 18px;
  border-radius: 999px;
  border: 1px solid rgba(255, 255, 255, 0.3);
  display: grid;
  place-items: center;
  color: #111318;
  transition: background 0.2s ease, border-color 0.2s ease;
}

.pick-check.on {
  background: #f5c76b;
  border-color: #f5c76b;
}

.pick-name {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.3;
}

.pick-bottom {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 6px;
}

.pick-quota {
  font-size: 11px;
  color: #f5c76b;
  font-weight: 600;
}

.pick-code {
  font-size: 9.5px;
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  color: rgba(255, 255, 255, 0.56);
}

.envelope-preview {
  border-radius: 1rem;
  border: 1px solid #bb9053;
  color: #ffe2aa;
  padding: 12px 14px;
  display: grid;
  gap: 10px;
  background:
    linear-gradient(147deg, #ffffff09 49.5%, #c7a16466 50%, transparent 50.5%) left top / 50% 85% no-repeat,
    linear-gradient(-147deg, #ffffff09 49.5%, #c7a16466 50%, transparent 50.5%) right top / 50% 85% no-repeat,
    repeating-linear-gradient(40deg, transparent 0 4px, #ffffff04 4px 5px),
    #171923;
  box-shadow: inset 0 0 0 4px #171923, inset 0 0 0 5px #c7a16455;
}

.ep-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 11px;
  color: rgba(255, 226, 170, 0.85);
}

.ep-tag {
  font-size: 10px;
  padding: 1px 7px;
  border-radius: 999px;
  border: 1px solid rgba(255, 226, 170, 0.3);
  background: rgba(0, 0, 0, 0.28);
}

.ep-center {
  display: flex;
  align-items: center;
  gap: 12px;
}

.ep-seal {
  width: 36px;
  height: 36px;
  border-radius: 999px;
  display: grid;
  place-items: center;
  flex: none;
  background: linear-gradient(135deg, #fff2c2, #ca9043);
  color: #332014;
  outline: 1px dashed #f5d69b;
  outline-offset: 2px;
}

.rule-hint {
  display: flex;
  align-items: flex-start;
  gap: 6px;
  font-size: 11.5px;
  color: var(--muted);
  line-height: 1.5;
}

@media (max-width: 520px) {
  .card-picker-grid {
    grid-template-columns: 1fr;
  }
}
</style>
