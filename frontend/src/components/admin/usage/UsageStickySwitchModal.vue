<template>
  <Teleport to="body">
    <div
      v-if="show && row"
      class="fixed inset-0 z-[9998] flex items-center justify-center bg-black/55 p-4 backdrop-blur-xs"
      @click.self="emit('close')"
    >
      <div class="w-full max-w-md rounded-2xl border border-gray-200 bg-white p-5 shadow-2xl dark:border-dark-700 dark:bg-dark-900">
        <div class="mb-4 flex items-center justify-between">
          <h3 class="text-base font-semibold text-gray-900 dark:text-white">
            粘性会话切号
          </h3>
          <button
            type="button"
            class="rounded-lg p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-800 dark:hover:text-gray-200"
            @click="emit('close')"
          >
            <Icon name="x" size="sm" />
          </button>
        </div>

        <div class="mb-4 space-y-1.5 rounded-xl bg-gray-50 p-3 text-xs dark:bg-dark-800/80">
          <div class="flex justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">用户</span>
            <span class="truncate font-medium text-gray-900 dark:text-gray-100">
              {{ row.user?.email || `#${row.user_id}` }}
            </span>
          </div>
          <div class="flex justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">分组</span>
            <span class="font-medium text-gray-900 dark:text-gray-100">
              {{ row.group?.name || (row.group_id ? `#${row.group_id}` : '-') }}
            </span>
          </div>
          <div class="flex justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">当前账号</span>
            <span class="truncate font-medium text-gray-900 dark:text-gray-100">
              {{ row.account?.name || (row.account_id ? `#${row.account_id}` : '-') }}
            </span>
          </div>
          <div class="flex justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">Session ID</span>
            <span
              v-if="hasSessionId"
              class="max-w-[230px] truncate font-mono text-gray-700 dark:text-gray-300"
              :title="row.session_id || ''"
            >
              {{ row.session_id }}
            </span>
            <span v-else class="text-amber-600 dark:text-amber-400">无显式 Session ID</span>
          </div>
        </div>

        <div v-if="!hasSessionId" class="mb-4 rounded-xl border border-amber-200 bg-amber-50 p-3 text-xs text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-300">
          该条请求未携带显式 Session ID（可能走内容派生哈希），无法单会话指定改绑；点击下方按钮将<strong>释放当前账号在该分组内的全部粘性会话</strong>，下一次请求自动重选账号。
        </div>

        <div v-else class="mb-4 space-y-3">
          <div class="grid grid-cols-2 gap-2">
            <button
              type="button"
              class="rounded-xl border px-3 py-2.5 text-left text-xs transition-colors"
              :class="mode === 'break'
                ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/20 dark:text-primary-300'
                : 'border-gray-200 text-gray-700 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-300 dark:hover:bg-dark-800'"
              @click="mode = 'break'"
            >
              <div class="font-semibold">打断粘性（自动重选）</div>
              <div class="mt-0.5 text-[11px] opacity-80">清除绑定，下一次请求按优先级重选</div>
            </button>
            <button
              type="button"
              class="rounded-xl border px-3 py-2.5 text-left text-xs transition-colors"
              :class="mode === 'rebind'
                ? 'border-primary-500 bg-primary-50 text-primary-700 dark:border-primary-400 dark:bg-primary-900/20 dark:text-primary-300'
                : 'border-gray-200 text-gray-700 hover:bg-gray-50 dark:border-dark-700 dark:text-gray-300 dark:hover:bg-dark-800'"
              @click="mode = 'rebind'"
            >
              <div class="font-semibold">指定目标账号改绑</div>
              <div class="mt-0.5 text-[11px] opacity-80">直接把粘性改写到指定账号</div>
            </button>
          </div>

          <div v-if="mode === 'rebind'" class="space-y-1.5">
            <label class="block text-xs font-medium text-gray-700 dark:text-gray-300">
              选择同分组可用账号
            </label>
            <div v-if="loadingAccounts" class="py-2 text-xs text-gray-500 dark:text-gray-400">
              正在加载可用账号...
            </div>
            <select
              v-else
              v-model.number="selectedTargetId"
              class="input w-full text-sm"
            >
              <option :value="0" disabled>请选择目标账号</option>
              <option
                v-for="acc in candidateAccounts"
                :key="acc.id"
                :value="acc.id"
              >
                #{{ acc.id }} · {{ acc.name }} ({{ acc.type }})
              </option>
            </select>
            <p v-if="!loadingAccounts && candidateAccounts.length === 0" class="text-xs text-amber-600 dark:text-amber-400">
              当前分组暂无其他可调度账号。
            </p>
          </div>
        </div>

        <div class="flex items-center justify-end gap-2">
          <button
            type="button"
            class="btn btn-secondary text-sm"
            :disabled="submitting"
            @click="emit('close')"
          >
            取消
          </button>
          <button
            type="button"
            class="btn btn-primary text-sm"
            :disabled="submitting || (hasSessionId && mode === 'rebind' && !selectedTargetId)"
            @click="handleConfirm"
          >
            {{ submitting ? '处理中...' : confirmLabel }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { adminAPI } from '@/api/admin'
import { useAppStore } from '@/stores/app'
import Icon from '@/components/icons/Icon.vue'
import type { Account, AdminUsageLog } from '@/types'

const props = defineProps<{
  show: boolean
  row: AdminUsageLog | null
}>()

const emit = defineEmits<{
  close: []
  switched: []
}>()

const appStore = useAppStore()
const mode = ref<'break' | 'rebind'>('break')
const submitting = ref(false)
const loadingAccounts = ref(false)
const candidateAccounts = ref<Account[]>([])
const selectedTargetId = ref<number>(0)

const hasSessionId = computed(() => Boolean(props.row?.session_id?.trim()))

const confirmLabel = computed(() => {
  if (!hasSessionId.value) return '释放该账号本分组粘性'
  return mode.value === 'rebind' ? '确认改绑' : '确认打断粘性'
})

const loadGroupAccounts = async () => {
  if (!props.row?.group_id) {
    candidateAccounts.value = []
    return
  }
  loadingAccounts.value = true
  try {
    const res = await adminAPI.accounts.list(1, 100, {
      group: String(props.row.group_id),
      status: 'active'
    })
    const items = res.items || []
    candidateAccounts.value = items.filter(
      (acc) => acc.schedulable && acc.id !== props.row?.account_id
    )
    selectedTargetId.value = candidateAccounts.value[0]?.id ?? 0
  } catch (err: any) {
    appStore.showError(err?.message || '加载同分组账号失败')
    candidateAccounts.value = []
  } finally {
    loadingAccounts.value = false
  }
}

watch(
  () => [props.show, props.row?.id],
  ([visible]) => {
    if (visible && props.row) {
      mode.value = 'break'
      selectedTargetId.value = 0
      candidateAccounts.value = []
    }
  }
)

watch(mode, (nextMode) => {
  if (nextMode === 'rebind' && props.show && candidateAccounts.value.length === 0) {
    void loadGroupAccounts()
  }
})

const handleConfirm = async () => {
  if (!props.row || !props.row.group_id) {
    appStore.showError('该条记录缺少分组信息，无法操作粘性会话')
    return
  }
  submitting.value = true
  try {
    const platform = props.row.group?.platform || 'openai'
    const res = await adminAPI.usage.switchStickySession({
      group_id: props.row.group_id,
      platform,
      session_id: props.row.session_id?.trim() || '',
      current_account_id: props.row.account_id ?? undefined,
      target_account_id: hasSessionId.value && mode.value === 'rebind' ? selectedTargetId.value : null
    })
    if (res.mode === 'rebind') {
      appStore.showSuccess(`已将会话改绑至 #${res.target_account_id} ${res.target_account_name || ''}`)
    } else if (res.mode === 'clear_account') {
      appStore.showSuccess(`已释放该账号在本分组的 ${res.cleared_count ?? 0} 个粘性会话`)
    } else {
      appStore.showSuccess('已打断该会话粘性绑定，下次请求将自动重选账号')
    }
    emit('switched')
    emit('close')
  } catch (err: any) {
    appStore.showError(err?.message || '操作粘性会话失败')
  } finally {
    submitting.value = false
  }
}
</script>
