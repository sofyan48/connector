import { usePreferredDark, useStorage } from '@vueuse/core'
import { computed, watchEffect } from 'vue'

export type ThemeMode = 'light' | 'dark' | 'system'

// Shared with plugin pages, which load /script/darktheme.js. A missing value means "system"
const stored = useStorage<string | null>('theme', null, localStorage, { writeDefaults: false })
const systemDark = usePreferredDark()

export const themeMode = computed<ThemeMode>({
  get: () => (stored.value === 'light' || stored.value === 'dark' ? stored.value : 'system'),
  set: (mode) => {
    stored.value = mode === 'system' ? null : mode
  },
})

export const isDark = computed(() =>
  themeMode.value === 'system' ? systemDark.value : themeMode.value === 'dark',
)

watchEffect(() => document.documentElement.classList.toggle('dark', isDark.value))
