<template>
  <span
    class="relative inline-flex items-baseline cursor-help border-b border-dashed border-current/50"
    tabindex="0"
    @mouseenter="handleOpen"
    @mouseleave="open = false"
    @focus="handleOpen"
    @blur="open = false"
  >
    <slot />
    <span
      v-if="open"
      role="tooltip"
      class="pointer-events-none absolute bottom-full left-1/2 z-50 mb-2 -translate-x-1/2 whitespace-nowrap rounded-lg border border-gray-700/80 bg-gray-900/95 px-2.5 py-1.5 text-xs font-normal text-gray-100 shadow-lg"
    >
      <span v-if="loading">估算中...</span>
      <span v-else>{{ estimateText }}</span>
    </span>
  </span>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { apiClient } from '@/api/client'

const props = defineProps<{
  etokens: number
}>()

const open = ref(false)
const loading = ref(false)
const ratio = ref<number | null>(cachedRatio)

async function handleOpen() {
  open.value = true
  if (ratio.value !== null) return
  loading.value = true
  try {
    ratio.value = await fetchApproxRatio()
  } finally {
    loading.value = false
  }
}

const estimateText = computed(() => {
  const r = ratio.value ?? 2.7
  const raw = Math.max(0, props.etokens * r)
  if (raw >= 100_000_000) {
    const yi = Math.round(raw / 10_000_000) / 10
    return `约合 ~${yi} 亿 Token`
  }
  if (raw >= 1_000_000) {
    const wan = Math.round(raw / 100_000) * 10
    return `约合 ~${wan.toLocaleString('zh-CN')} 万 Token`
  }
  if (raw >= 10_000) {
    const wan = Math.max(1, Math.round(raw / 10_000))
    return `约合 ~${wan} 万 Token`
  }
  return `约合 ~${Math.round(raw).toLocaleString('zh-CN')} Token`
})
</script>

<script lang="ts">
let cachedRatio: number | null = null
let inflightRatio: Promise<number> | null = null

async function fetchApproxRatio(): Promise<number> {
  if (cachedRatio !== null) return cachedRatio
  if (!inflightRatio) {
    inflightRatio = apiClient
      .get<{ approx_tokens_per_etoken?: number }>('/user/etoken-estimate')
      .then((res) => {
        const val = Number(res?.data?.approx_tokens_per_etoken)
        cachedRatio = Number.isFinite(val) && val > 0 ? val : 2.7
        return cachedRatio
      })
      .catch(() => {
        cachedRatio = 2.7
        return cachedRatio
      })
      .finally(() => {
        inflightRatio = null
      })
  }
  return inflightRatio
}
</script>
