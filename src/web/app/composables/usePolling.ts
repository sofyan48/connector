import { useDocumentVisibility } from '@vueuse/core'
import { onScopeDispose, ref, shallowRef, watch } from 'vue'
import { api, errorMessage } from '@/lib/api'

/** Load a path now and then every `interval` ms, while the page is visible */
export function usePolling<T>(path: string, interval: number) {
  const data = shallowRef<T>()
  const error = ref('')
  const visibility = useDocumentVisibility()
  let timer: ReturnType<typeof setTimeout> | undefined
  let latest = 0

  async function refresh() {
    clearTimeout(timer)
    const run = ++latest
    try {
      const result = await api.get<T>(path)
      if (run !== latest) return
      data.value = result
      error.value = ''
    }
    catch (e) {
      if (run !== latest) return
      error.value = errorMessage(e)
    }
    if (visibility.value === 'visible') timer = setTimeout(refresh, interval)
  }

  watch(visibility, (state) => {
    if (state === 'visible') refresh()
    else clearTimeout(timer)
  })
  onScopeDispose(() => {
    latest++
    clearTimeout(timer)
  })
  refresh()

  return { data, error, refresh }
}
