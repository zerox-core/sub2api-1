<template>
  <span
    class="group relative inline-flex cursor-help items-center align-middle"
    tabindex="0"
    :aria-label="t('rewardCards.etoken.tooltip')"
    @click.stop
  >
    <Icon
      name="infoCircle"
      size="xs"
      :class="
        light
          ? 'text-white/75 group-hover:text-white'
          : 'text-[var(--muted)] group-hover:text-[var(--accent)]'
      "
    />
    <span
      role="tooltip"
      class="pointer-events-none invisible absolute bottom-full left-1/2 z-50 mb-1.5 w-52 -translate-x-1/2 whitespace-normal rounded-lg bg-[#111318]/95 px-2.5 py-1.5 text-left text-[11px] font-normal leading-snug text-white opacity-0 shadow-lg ring-1 ring-white/10 transition-opacity duration-150 group-hover:visible group-hover:opacity-100 group-focus:visible group-focus:opacity-100"
    >
      {{ t('rewardCards.etoken.tooltip') }}
    </span>
  </span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

withDefaults(
  defineProps<{
    light?: boolean
    mode?: 'banner' | 'compact' | 'tooltip'
  }>(),
  {
    light: false,
    mode: 'tooltip',
  },
)

const { t } = useI18n()
</script>
