import { computed, ref, readonly, watchEffect } from 'vue'

export const themeModes = ['system', 'light', 'dark'] as const
export type ThemeMode = typeof themeModes[number]
const storageKey = 'sub2api_theme_mode'

function readMode(): ThemeMode {
  try {
    const value = localStorage.getItem(storageKey)
    if (value === 'light' || value === 'dark') return value
  } catch {
    // Private browsing may disable storage.
  }
  return 'system'
}

const mode = ref<ThemeMode>(readMode())
const media = window.matchMedia?.('(prefers-color-scheme: dark)')
const systemDark = ref(media?.matches ?? false)
export const isDark = computed(() => mode.value === 'system' ? systemDark.value : mode.value === 'dark')
export const themeMode = readonly(mode)

export function setThemeMode(value: ThemeMode) {
  mode.value = value
  try {
    localStorage.setItem(storageKey, value)
  } catch {
    // The selection still applies for this session.
  }
}

export function initTheme() {
  media?.addEventListener('change', event => { systemDark.value = event.matches })
  window.addEventListener('storage', event => {
    if (!event.key || event.key === storageKey) mode.value = readMode()
  })
  watchEffect(() => document.documentElement.classList.toggle('dark', isDark.value))
}
