import { refDebounced, useSessionStorage, useStorage } from '@vueuse/core'
import type { Ref, WatchSource } from 'vue'
import { computed, reactive, ref, watch } from 'vue'
import type { Params } from '@/lib/api'
import { api } from '@/lib/api'
import { useResource } from './useResource'

interface Page<T> { Items: T[], Total: number, Page: number, Pages: number }

/**
 * A list that Connector searches and sends page by page.
 * A change of `params` goes back to the first page.
 * `Extra` is what the API sends in addition to the page, see `data`.
 */
export function usePagedList<T, Extra = unknown>(path: string, options: {
  method?: 'get' | 'post'
  params?: () => Params
  /** Keep the page under this key while the tab is open, to return to it from another view */
  remember?: string
} = {}) {
  const search = ref('')
  const query = refDebounced(search, 250)
  const page = options.remember ? useSessionStorage(options.remember, 1) : ref(1)
  const pageSize = useStorage('list_pageSize', 20)
  const params = computed(() => options.params?.() ?? {})

  const { data, error, reload } = useResource(async () => {
    const result = await api[options.method ?? 'get']<Page<T> & Extra>(path, { ...params.value, search: query.value, page: page.value, pageSize: pageSize.value })
    // The page may no longer exist, for example after its last entry was deleted
    if (page.value > result.Pages) page.value = result.Pages
    return result
  })
  // Compared as text, as a computed object is new after every change
  const filter: WatchSource[] = [query, pageSize, () => JSON.stringify(params.value)]
  watch(filter, () => page.value = 1)
  watch([page, ...filter], reload)

  return reactive({
    search,
    page: page as Ref<number>,
    pageSize,
    error,
    reload,
    data: computed(() => data.value),
    rows: computed(() => data.value?.Items),
    total: computed(() => data.value?.Total ?? 0),
    pages: computed(() => data.value?.Pages ?? 1),
  })
}
