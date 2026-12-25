import { createSharedComposable } from '@vueuse/core'
import type { Plugin } from '@/lib/plugins'
import { usePolling } from './usePolling'

/** The installed plugins. All components share one list, so `refresh` also updates the menu. */
export const usePlugins = createSharedComposable(() => {
  const { data: plugins, error, refresh } = usePolling<Plugin[] | null>('/api/plugins/list', 60_000)
  return { plugins, error, refresh }
})
