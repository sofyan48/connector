import { useDocumentVisibility } from '@vueuse/core'
import { onScopeDispose, watch } from 'vue'

/** Call `load` now and then every `interval` ms, while the component is in use and the page is visible */
export function useRefresh(load: () => Promise<unknown>, interval: number) {
  const visibility = useDocumentVisibility()
  let timer: ReturnType<typeof setTimeout> | undefined
  let latest = 0

  async function refresh() {
    clearTimeout(timer)
    const run = ++latest
    await load()
    if (run === latest && visibility.value === 'visible') timer = setTimeout(refresh, interval)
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

  return refresh
}
