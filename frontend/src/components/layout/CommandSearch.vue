<script setup lang="ts">
import { computed, ref, nextTick } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAuthStore } from '@/stores/auth'
import { series, usePreviewStore } from '@/mock/store'
import Icon from '@/components/icons/Icon.vue'
import AssetSheet from '@/components/assets/AssetSheet.vue'

interface Item {
  path: string
  label: string
  children?: Item[]
  expandOnly?: boolean
}
const props = defineProps<{ collapsed: boolean; personal: Item[]; management: Item[]; compact?: boolean }>()
const emit = defineEmits<{ navigate: [path: string] }>()
const auth = useAuthStore()
const router = useRouter()
const { t } = useI18n()
const preview = import.meta.env.VITE_MOCK_API === '1' ? usePreviewStore() : null
const open = ref(false)
const query = ref('')
const input = ref<HTMLInputElement>()
function show() {
  query.value = ''
  open.value = true
  nextTick(() => input.value?.focus())
}
useEventListener(window, 'keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    e.preventDefault()
    show()
  }
})
function flatten(items: Item[]): Item[] {
  return items.flatMap((item) => [...(item.expandOnly ? [] : [item]), ...flatten(item.children ?? [])])
}
const results = computed(() => {
  const pages = flatten([...props.personal, ...(auth.isAdmin || preview ? props.management : [])])
  const list = pages.map(({ path, label }) => ({
    label,
    hint: path,
    run() {
      if (preview && path.startsWith('/admin/')) preview.user.role = 'admin'
      emit('navigate', path)
      router.push(path)
    },
  }))
  if (preview) {
    for (const key of ['ledger', 'gateway', 'pack'] as const) {
      list.unshift({
        label: t('assets.' + key),
        hint: '↗',
        run() {
          if (key === 'gateway') preview.gateway()
          else preview.dialog = key
        },
      })
    }
    if (!pages.some((item) => item.path === '/model-plaza')) {
      list.push({
        label: t('nav.modelPlaza'),
        hint: '/model-plaza',
        run() {
          router.push('/model-plaza')
        },
      })
    }
    series.forEach((s, sku) =>
      list.push({
        label: s.name + ' · ' + s.code,
        hint: t('assets.market'),
        run() {
          emit('navigate', '/market')
          router.push({ path: '/market', query: { sku } })
        },
      }),
    )
  }
  return list.filter((item) =>
    (item.label + item.hint).toLowerCase().includes(query.value.trim().toLowerCase()),
  )
})
function select(index: number) {
  if (!results.value[index]) return
  open.value = false
  results.value[index].run()
}
</script>
<template>
  <div :class="compact ? 'portal-search' : 'mx-3 mb-2'">
    <div
      v-if="auth.isAdmin && !collapsed && !compact"
      class="mb-2 rounded bg-slate-800 px-3 py-1 text-xs text-white"
    >
      {{ t('assets.admin') }} · Sub2API
    </div>
    <button
      class="flex w-full items-center justify-center gap-2 rounded-lg border border-gray-200 p-2 text-xs text-gray-600 dark:border-dark-600 dark:text-gray-300"
      :aria-label="t('assets.search')"
      @click="show"
    >
      <Icon name="search" size="sm" /><template v-if="!collapsed"
        ><span v-if="!compact">{{ t('assets.search') }}</span><kbd class="ml-auto">⌘ K</kbd></template
      >
    </button>
    <Teleport to="body">
      <AssetSheet v-if="open" :title="t('assets.search')" @close="open = false">
        <input
          ref="input"
          v-model="query"
          type="search"
          :placeholder="t('assets.search')"
          @keydown.enter.prevent="select(0)"
        />
        <div class="max-h-[55vh] overflow-y-auto">
          <button
            v-for="(result, i) in results"
            :key="result.label + result.hint"
            class="line w-full rounded-lg p-2 text-left hover:bg-[var(--tint)]"
            @click="select(i)"
          >
            {{ result.label }}<small>{{ result.hint }}</small>
          </button>
          <p v-if="!results.length">{{ t('assets.empty') }}</p>
        </div>
      </AssetSheet>
    </Teleport>
  </div>
</template>
