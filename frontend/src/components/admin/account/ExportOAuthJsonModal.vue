<template>
  <BaseDialog
    :show="show"
    :title="dialogTitle"
    width="wide"
    close-on-click-outside
    @close="emit('close')"
  >
    <div class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-gray-200 bg-gray-50 px-3.5 py-2.5 text-xs dark:border-dark-700 dark:bg-dark-800/70">
        <div class="space-y-0.5">
          <div class="font-medium text-gray-900 dark:text-gray-100">
            {{ account?.name || '-' }}
            <span v-if="account" class="ml-1.5 rounded bg-primary-100 px-1.5 py-0.5 text-[11px] font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300">
              {{ account.platform }} / {{ account.type }}
            </span>
          </div>
          <div class="text-gray-500 dark:text-dark-400">
            标准 Sub2API 迁移格式（<code class="font-mono">sub2api-data</code> v1），可直接用于「导入数据」。包含敏感凭据，请妥善保管。
          </div>
        </div>
        <label class="inline-flex shrink-0 cursor-pointer items-center gap-2 text-xs font-medium text-gray-700 dark:text-gray-300">
          <input
            v-model="includeProxies"
            type="checkbox"
            class="h-4 w-4 rounded border-gray-300 text-primary-600 focus:ring-primary-500"
          />
          <span>包含代理配置</span>
        </label>
      </div>

      <div class="relative">
        <pre
          class="max-h-80 overflow-auto rounded-xl border border-gray-200 bg-gray-950 p-3.5 font-mono text-xs leading-relaxed text-emerald-300 dark:border-dark-700"
        >{{ formattedJson }}</pre>
      </div>
    </div>

    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-2.5">
        <button type="button" class="btn btn-secondary" @click="emit('close')">
          {{ t('common.close') }}
        </button>
        <button
          type="button"
          class="btn btn-secondary inline-flex items-center gap-1.5"
          :disabled="!formattedJson"
          @click="handleCopy"
        >
          <Icon name="copy" size="sm" />
          <span>{{ copied ? '已复制 JSON' : '复制 JSON' }}</span>
        </button>
        <button
          type="button"
          class="btn btn-primary inline-flex items-center gap-1.5"
          :disabled="!formattedJson"
          @click="handleDownload"
        >
          <Icon name="download" size="sm" />
          <span>下载 .json 文件</span>
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { Icon } from '@/components/icons'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'
import type { Account, AdminDataPayload } from '@/types'

const props = defineProps<{
  show: boolean
  account: Account | null
  payload: AdminDataPayload | null
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const { copyToClipboard } = useClipboard()

const includeProxies = ref(false)
const copied = ref(false)

watch(
  () => props.show,
  (open) => {
    if (open) {
      includeProxies.value = false
      copied.value = false
    }
  }
)

const dialogTitle = computed(() =>
  props.account ? `导出 Sub2API JSON · ${props.account.name}` : '导出 Sub2API JSON'
)

const normalizedPayload = computed<AdminDataPayload | null>(() => {
  if (!props.payload) return null
  const accounts = (props.payload.accounts || []).map((acc) => {
    if (includeProxies.value) {
      return { ...acc }
    }
    const rest = { ...acc }
    delete rest.proxy_key
    return rest
  })
  return {
    type: 'sub2api-data',
    version: 1,
    exported_at: props.payload.exported_at || new Date().toISOString(),
    proxies: includeProxies.value ? [...(props.payload.proxies || [])] : [],
    accounts
  }
})

const formattedJson = computed(() => {
  if (!normalizedPayload.value) return ''
  return JSON.stringify(normalizedPayload.value, null, 2)
})

const handleCopy = async () => {
  if (!formattedJson.value) return
  await copyToClipboard(formattedJson.value, '已复制 Sub2API JSON')
  copied.value = true
  window.setTimeout(() => {
    copied.value = false
  }, 1800)
}

const sanitizeFilenamePart = (raw: string): string => {
  const cleaned = raw.trim().replace(/[^a-zA-Z0-9._-]+/g, '_').replace(/^_+|_+$/g, '')
  return cleaned || 'account'
}

const handleDownload = () => {
  if (!formattedJson.value) return
  const now = new Date()
  const pad2 = (value: number) => String(value).padStart(2, '0')
  const ts = `${now.getFullYear()}${pad2(now.getMonth() + 1)}${pad2(now.getDate())}${pad2(now.getHours())}${pad2(now.getMinutes())}${pad2(now.getSeconds())}`
  const namePart = sanitizeFilenamePart(props.account?.name || `id-${props.account?.id || 'oauth'}`)
  const filename = `sub2api-oauth-${namePart}-${ts}.json`
  const blob = new Blob([formattedJson.value], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.click()
  URL.revokeObjectURL(url)
  appStore.showSuccess(`已导出 ${filename}`)
}
</script>
