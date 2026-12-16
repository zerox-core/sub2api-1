<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { setThemeMode, themeMode, themeModes, type ThemeMode } from '@/composables/useTheme'
import Icon from '@/components/icons/Icon.vue'

const { t } = useI18n()
function selectMode(event: Event) {
  setThemeMode((event.target as HTMLSelectElement).value as ThemeMode)
}
</script>

<template>
  <div class="theme-switch" :title="t('portal.appearance') + ' · ' + t('portal.theme.' + themeMode)">
    <svg v-if="themeMode === 'system'" width="19" height="19" viewBox="0 0 24 24" fill="none"
      stroke="currentColor" stroke-width="1.7" stroke-linecap="round" aria-hidden="true">
      <rect x="2" y="4" width="20" height="14" rx="3" />
      <path d="M12 18v3m-4 0h8" />
    </svg>
    <Icon v-else :name="themeMode === 'light' ? 'sun' : 'moon'" />
    <select :value="themeMode" :aria-label="t('portal.appearance')" @change="selectMode">
      <option v-for="mode in themeModes" :key="mode" :value="mode">{{ t('portal.theme.' + mode) }}</option>
    </select>
  </div>
</template>

<style scoped>
.theme-switch {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  border-radius: 50%;
  color: var(--text);
}
.theme-switch:hover { background: var(--line); }
.theme-switch:focus-within { outline: 2px solid var(--accent); }
.theme-switch select {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  cursor: pointer;
}
</style>
