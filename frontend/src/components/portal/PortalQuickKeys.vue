<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { usePreviewStore } from '@/mock/store'
import { keysAPI } from '@/api/keys'
import { useAppStore } from '@/stores/app'
import type { ApiKey } from '@/types'
import Icon from '@/components/icons/Icon.vue'

const isMock = import.meta.env.VITE_MOCK_API === '1'
const p = usePreviewStore()
const appStore = useAppStore()

const realKeys = ref<ApiKey[]>([])
const loading = ref(false)
const submitting = ref(false)
const creating = ref(false)
const newName = ref('')
const newUseRewardCards = ref(true)
const copiedId = ref<number | null>(null)
const revealedIds = ref<Record<number, boolean>>({})

function maskApiKey(raw: string): string {
  if (!raw) return 'sk-••••••'
  if (raw.length <= 10) {
    return `${raw.slice(0, 4)}••••${raw.slice(-2)}`
  }
  return `${raw.slice(0, 6)}••••••${raw.slice(-4)}`
}

function toggleReveal(id: number) {
  revealedIds.value = {
    ...revealedIds.value,
    [id]: !revealedIds.value[id],
  }
}

interface QuickKeyItem {
  id: number
  name: string
  key: string
  status: string
  use_reward_cards: boolean
}

const displayKeys = computed<QuickKeyItem[]>(() => {
  if (isMock) return p.keys
  return realKeys.value.map((k) => ({
    id: k.id,
    name: k.name,
    key: k.key,
    status: k.status,
    use_reward_cards: k.use_reward_cards !== false,
  }))
})

const activeCount = computed(() => displayKeys.value.filter((k) => k.status === 'active').length)

function toast(msg: string, isError = false) {
  if (isMock) {
    p.notify(msg)
  } else if (isError) {
    appStore.showError(msg)
  } else {
    appStore.showSuccess(msg)
  }
}

async function loadKeys() {
  if (isMock) return
  loading.value = true
  try {
    const res = await keysAPI.list(1, 20)
    realKeys.value = res.items ?? []
  } catch {
    realKeys.value = []
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  void loadKeys()
})

async function createKey() {
  const trimmed = newName.value.trim()
  if (!trimmed || submitting.value) return
  if (isMock) {
    const nextId = Math.max(0, ...p.keys.map((k) => k.id)) + 1
    const rand = Math.random().toString(36).slice(2, 10)
    const fullKey = `sk-sub2-${rand}${nextId}`
    p.keys.unshift({
      id: nextId,
      name: trimmed,
      use_reward_cards: newUseRewardCards.value,
      status: 'active',
      key: fullKey,
      group_id: 1,
      ip_whitelist: [],
      ip_blacklist: [],
      quota: 0,
      quota_used: 0,
      created_at: new Date().toISOString(),
    })
    newName.value = ''
    creating.value = false
    void copyKey(nextId, fullKey)
    toast(`已创建密钥「${trimmed}」并复制`)
    return
  }

  submitting.value = true
  try {
    const created = await keysAPI.create(
      trimmed,
      undefined,
      undefined,
      undefined,
      undefined,
      undefined,
      undefined,
      undefined,
      newUseRewardCards.value,
    )
    realKeys.value.unshift(created)
    newName.value = ''
    creating.value = false
    await copyKey(created.id, created.key)
    toast(`已创建密钥「${created.name}」并复制`)
  } catch (err: any) {
    toast(err?.message || '创建密钥失败', true)
  } finally {
    submitting.value = false
  }
}

async function copyKey(id: number, keyValue: string) {
  try {
    await navigator.clipboard.writeText(keyValue)
  } catch {
    // Fallback silently
  }
  copiedId.value = id
  toast('API Key 已复制到剪贴板')
  setTimeout(() => {
    if (copiedId.value === id) copiedId.value = null
  }, 1800)
}

async function toggleKeyStatus(id: number) {
  if (isMock) {
    const item = p.keys.find((k) => k.id === id)
    if (!item) return
    item.status = item.status === 'active' ? 'disabled' : 'active'
    toast(item.status === 'active' ? `已启用密钥「${item.name}」` : `已暂停密钥「${item.name}」`)
    return
  }

  const item = realKeys.value.find((k) => k.id === id)
  if (!item) return
  const nextStatus = item.status === 'active' ? 'inactive' : 'active'
  try {
    const updated = await keysAPI.toggleStatus(id, nextStatus)
    Object.assign(item, updated)
    toast(nextStatus === 'active' ? `已启用密钥「${item.name}」` : `已暂停密钥「${item.name}」`)
  } catch (err: any) {
    toast(err?.message || '更新密钥状态失败', true)
  }
}

async function toggleRewardCards(id: number) {
  if (isMock) {
    const item = p.keys.find((k) => k.id === id)
    if (!item) return
    item.use_reward_cards = !item.use_reward_cards
    toast(
      item.use_reward_cards
        ? `「${item.name}」已开启奖励卡优先抵扣`
        : `「${item.name}」已关闭奖励卡抵扣`,
    )
    return
  }

  const item = realKeys.value.find((k) => k.id === id)
  if (!item) return
  const nextVal = !(item.use_reward_cards !== false)
  try {
    const updated = await keysAPI.update(id, { use_reward_cards: nextVal })
    Object.assign(item, updated)
    toast(
      nextVal
        ? `「${item.name}」已开启奖励卡优先抵扣`
        : `「${item.name}」已关闭奖励卡抵扣`,
    )
  } catch (err: any) {
    toast(err?.message || '更新奖励卡设置失败', true)
  }
}
</script>

<template>
  <section class="surface quick-keys">
    <div class="line flex-wrap gap-2">
      <div class="flex items-center gap-2">
        <h3>API 密钥快捷管理</h3>
        <span class="tag">{{ activeCount }}/{{ displayKeys.length }} 启用</span>
      </div>
      <div class="flex items-center gap-2">
        <button type="button" class="secondary quick-btn" @click="creating = !creating">
          <Icon name="plus" size="xs" />{{ creating ? '取消' : '新建密钥' }}
        </button>
        <RouterLink class="link" to="/keys">
          全部<Icon name="chevronRight" size="sm" />
        </RouterLink>
      </div>
    </div>

    <Transition name="slide-fade">
      <form v-if="creating" class="create-key-form" @submit.prevent="createKey">
        <input
          v-model="newName"
          type="text"
          maxlength="32"
          placeholder="输入密钥名称（如 Cursor / Claude Code）"
          required
        />
        <label class="reward-check">
          <input v-model="newUseRewardCards" type="checkbox" />
          <span>优先抵扣奖励卡</span>
        </label>
        <button type="submit" class="primary quick-btn" :disabled="!newName.trim() || submitting">
          {{ submitting ? '创建中…' : '创建并复制' }}
        </button>
      </form>
    </Transition>

    <div class="keys-list">
      <p v-if="loading && !displayKeys.length" class="py-4 text-center text-xs text-[var(--muted)]">
        正在加载密钥…
      </p>
      <p v-else-if="!displayKeys.length" class="py-4 text-center text-xs text-[var(--muted)]">
        还没有 API 密钥，点击右上角「新建密钥」快速创建
      </p>
      <div
        v-for="item in displayKeys.slice(0, 4)"
        :key="item.id"
        class="key-row"
        :class="{ paused: item.status !== 'active' }"
      >
        <div class="min-w-0 flex-1">
          <div class="flex items-center gap-2">
            <span class="status-dot" :class="{ on: item.status === 'active' }" />
            <b class="truncate text-sm">{{ item.name }}</b>
          </div>
          <code class="key-mask">{{ revealedIds[item.id] ? item.key : maskApiKey(item.key) }}</code>
        </div>

        <div class="key-ops">
          <button
            type="button"
            class="pill-toggle"
            :class="{ on: item.use_reward_cards }"
            title="切换是否优先抵扣奖励卡"
            @click="toggleRewardCards(item.id)"
          >
            {{ item.use_reward_cards ? '卡包优先' : '仅余额' }}
          </button>

          <button
            type="button"
            class="icon-mini"
            :title="revealedIds[item.id] ? '隐藏密钥' : '显示密钥'"
            @click="toggleReveal(item.id)"
          >
            <Icon :name="revealedIds[item.id] ? 'eyeOff' : 'eye'" size="xs" />
          </button>

          <button
            type="button"
            class="icon-mini"
            :title="copiedId === item.id ? '已复制' : '复制密钥'"
            @click="copyKey(item.id, item.key)"
          >
            <Icon :name="copiedId === item.id ? 'check' : 'copy'" size="xs" />
          </button>

          <button
            type="button"
            class="pill-toggle"
            :class="{ on: item.status === 'active' }"
            @click="toggleKeyStatus(item.id)"
          >
            {{ item.status === 'active' ? '启用' : '暂停' }}
          </button>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
.quick-keys {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.quick-btn {
  min-height: 30px;
  padding: 4px 12px;
  font-size: 12px;
}

.create-key-form {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--inner-radius);
  background: var(--surface-2);
  border: 1px solid var(--line);
}

.create-key-form input[type='text'] {
  flex: 1 1 180px;
  min-height: 32px;
  font-size: 13px;
}

.reward-check {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--muted);
  cursor: pointer;
  white-space: nowrap;
}

.keys-list {
  display: grid;
  gap: 8px;
}

.key-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--inner-radius);
  background: var(--surface-2);
  border: 1px solid var(--line);
  transition: border-color 0.2s var(--ease), opacity 0.2s ease;
}

.key-row:hover {
  border-color: var(--line-strong);
}

.key-row.paused {
  opacity: 0.62;
}

.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--muted);
  flex: none;
}

.status-dot.on {
  background: var(--green);
  box-shadow: 0 0 8px color-mix(in srgb, var(--green) 60%, transparent);
}

.key-mask {
  display: block;
  margin-top: 2px;
  font-size: 11px;
  color: var(--muted);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
}

.key-ops {
  display: flex;
  align-items: center;
  gap: 6px;
  flex: none;
}

.pill-toggle {
  padding: 3px 9px;
  border-radius: 999px;
  font-size: 11px;
  color: var(--muted);
  background: var(--surface);
  border: 1px solid var(--line);
  transition: color 0.2s var(--ease), border-color 0.2s var(--ease), background 0.2s var(--ease);
}

.pill-toggle.on {
  color: var(--accent);
  border-color: var(--line-strong);
  background: var(--tint);
}

.icon-mini {
  width: 28px;
  height: 28px;
  border-radius: 8px;
  display: grid;
  place-items: center;
  color: var(--muted);
  background: var(--surface);
  border: 1px solid var(--line);
  transition: color 0.2s var(--ease), border-color 0.2s var(--ease);
}

.icon-mini:hover {
  color: var(--accent);
  border-color: var(--line-strong);
}

.slide-fade-enter-active,
.slide-fade-leave-active {
  transition: opacity 0.24s cubic-bezier(0.22, 1, 0.36, 1), transform 0.24s cubic-bezier(0.22, 1, 0.36, 1);
}

.slide-fade-enter-from,
.slide-fade-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}
</style>
