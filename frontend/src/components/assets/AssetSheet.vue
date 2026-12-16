<script setup lang="ts">
import '@/styles/assets.css'
import { useI18n } from 'vue-i18n'
import { onMounted, onBeforeUnmount, ref } from 'vue'
import Icon from '@/components/icons/Icon.vue'
defineProps<{ title: string; drawer?: boolean; canBack?: boolean; backLabel?: string }>()
defineEmits<{ close: []; back: [] }>()
const { t } = useI18n()
const el = ref<HTMLDialogElement>()
onMounted(() => el.value?.showModal())
onBeforeUnmount(() => el.value?.close())
</script>
<template>
  <div class="asset-ui">
    <dialog
      ref="el"
      :aria-label="title"
      :class="{ drawer }"
      @cancel.prevent="$emit('close')"
      @click.self="$emit('close')"
    >
      <div class="sheet-body">
        <header class="sheet-heading">
          <button v-if="canBack" type="button" class="sheet-back" @click="$emit('back')">
            <Icon name="arrowLeft" size="sm" />{{ backLabel || t('portal.back') }}
          </button>
          <h2>{{ title }}</h2>
          <button
            type="button"
            :aria-label="t('common.close')"
            :title="t('common.close')"
            class="tool sheet-close"
            @click="$emit('close')"
          >
            <Icon name="x" />
          </button>
        </header>
        <slot />
      </div>
    </dialog>
  </div>
</template>
