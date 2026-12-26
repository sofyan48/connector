import { api } from '@/lib/api'
import { useRefresh } from './useRefresh'
import { createResource } from './useResource'

/** Load a path now and then every `interval` ms, while the page is visible */
export function usePolling<T>(path: string, interval: number) {
  const { data, error, reload } = createResource(() => api.get<T>(path))
  return { data, error, refresh: useRefresh(reload, interval) }
}
