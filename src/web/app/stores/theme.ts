import { usePreferredDark, useStorage } from '@vueuse/core'
import { defineStore } from 'pinia'
import { computed, watchEffect } from 'vue'

export type ThemeMode = 'light' | 'dark' | 'system'

export const useThemeStore = defineStore('theme', () => {
  // Shared with plugin pages, which load /script/darktheme.js. A missing value means "system"
  const stored = useStorage<string | null>('theme', null, localStorage, { writeDefaults: false })
  const systemDark = usePreferredDark()

  const mode = computed<ThemeMode>({
    get: () => (stored.value === 'light' || stored.value === 'dark' ? stored.value : 'system'),
    set: (value) => {
      stored.value = value === 'system' ? null : value
    },
  })
  const isDark = computed(() => mode.value === 'system' ? systemDark.value : mode.value === 'dark')

  watchEffect(() => document.documentElement.classList.toggle('dark', isDark.value))

  return { stored, mode, isDark }
})
