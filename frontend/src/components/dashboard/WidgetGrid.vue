<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { VueDraggable } from 'vue-draggable-plus'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import AssetSheet from '@/components/assets/AssetSheet.vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ admin?: boolean }>()
const { t } = useI18n()
const mock = import.meta.env.VITE_MOCK_API === '1'
const namespace = 'dashboard.' + (mock ? 'preview.' : '') + 'v1.'
const personal = namespace + 'user.' + useAuthStore().user?.id
const defaults = namespace + 'defaults'
const adminKey = namespace + 'admin'
const editing = ref(false)
const target = ref(!!props.admin)
type Widget = { id: string; visible: boolean; full: boolean; enabled: boolean }
function factory(admin: boolean): Widget[] {
  const ids = admin
    ? ['actions', 'filters', 'models', 'trend', 'users']
    : [
        ...(mock ? ['wallet', 'cards', 'market', 'pool'] : ['cards']),
        'filters',
        'models',
        'trend',
        'recent',
        'actions',
      ]
  return ids.map((id) => ({
    id,
    visible: true,
    enabled: true,
    full: ['filters', 'users'].includes(id) || (admin && id === 'actions') || (!mock && id === 'cards'),
  }))
}
function read(key: string, base: Widget[]) {
  try {
    const rows: Widget[] = JSON.parse(localStorage.getItem(key) || 'null')
    if (
      Array.isArray(rows) &&
      rows.length === base.length &&
      base.every((item) => rows.some((row) => row.id === item.id))
    )
      return rows
  } catch {
    /* Old browser preferences may be malformed. */
  }
  return base
}
const preset = ref(read(defaults, factory(false)))
const personalRows = ref(read(personal, copyLayout(preset.value)))
const adminRows = ref(read(adminKey, factory(true)))
function copyLayout(rows: Widget[]) {
  return rows.map((row) => ({ ...row }))
}
const displayed = computed(() =>
  (props.admin ? adminRows.value : personalRows.value).filter((w) => w.enabled && w.visible),
)
const editingPreset = computed(() => props.admin && !target.value)
const rows = computed({
  get: () => (target.value ? adminRows.value : editingPreset.value ? preset.value : personalRows.value),
  set: (value: Widget[]) => {
    if (target.value) adminRows.value = value
    else if (editingPreset.value) preset.value = value
    else personalRows.value = value
  },
})
watch(adminRows, (v) => localStorage.setItem(adminKey, JSON.stringify(v)), { deep: true })
watch(personalRows, (v) => localStorage.setItem(personal, JSON.stringify(v)), { deep: true })
watch(
  preset,
  (v) => {
    localStorage.setItem(defaults, JSON.stringify(v))
    personalRows.value = copyLayout(v)
  },
  { deep: true },
)
function reset() {
  rows.value = props.admin ? factory(target.value) : copyLayout(preset.value)
}
</script>
<template>
  <div class="flex justify-end">
    <button class="btn btn-secondary btn-sm gap-2" @click="editing = true">
      <Icon name="grid" size="sm" />{{ t(admin ? 'assets.manage' : 'assets.custom') }}
    </button>
  </div>
  <div class="widget-grid">
    <section
      v-for="item in displayed"
      :key="item.id"
      class="min-w-0"
      :class="{ full: item.full, compact: mock && ['wallet', 'cards', 'pool', 'market'].includes(item.id) }"
    >
      <slot :name="item.id" />
    </section>
  </div>
  <AssetSheet
    v-if="editing"
    drawer
    :title="t(admin ? 'assets.manage' : 'assets.custom')"
    @close="editing = false"
  >
    <div v-if="admin" class="segments">
      <button :aria-pressed="target" @click="target = true">{{ t('assets.admin') }}</button>
      <button :aria-pressed="!target" @click="target = false">{{ t('assets.user') }}</button>
    </div>
    <VueDraggable v-model="rows" handle=".grip" :animation="160" class="rows">
      <div
        v-for="item in rows"
        v-show="item.enabled || editingPreset"
        :key="item.id"
        class="line flex-wrap"
      >
        <span class="grip flex items-center gap-2"
          ><Icon name="arrowsUpDown" size="sm" />{{ t('assets.' + item.id) }}</span
        >
        <div class="flex items-center gap-3">
          <label v-if="editingPreset"
            >{{ t('assets.enabled') }}<input v-model="item.enabled" role="switch" type="checkbox"
          /></label>
          <label
            >{{ t('assets.visible')
            }}<input v-model="item.visible" :disabled="!item.enabled" role="switch" type="checkbox"
          /></label>
          <button class="secondary" :disabled="!item.enabled" @click="item.full = !item.full">
            {{ t(item.full ? 'assets.full' : 'assets.half') }}
          </button>
        </div>
      </div>
    </VueDraggable>
    <button class="secondary" @click="reset">{{ t('assets.reset') }}</button>
  </AssetSheet>
</template>

<style scoped>
.widget-grid {
  display: grid;
  gap: 20px;
  grid-template-columns: minmax(0, 1fr);
}
.widget-grid > .full { grid-column: 1 / -1; }
@container (min-width: 680px) {
  .widget-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
}
@container (min-width: 1080px) {
  .widget-grid { grid-template-columns: repeat(4, minmax(0, 1fr)); }
  .widget-grid > section:not(.full, .compact) { grid-column: span 2; }
}
</style>
