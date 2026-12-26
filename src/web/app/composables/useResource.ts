import type { Ref } from 'vue'
import { ref, shallowRef } from 'vue'
import { errorMessage } from '@/lib/api'

/** Something that is loaded with `reload`. A slow answer never replaces a newer one. */
export function createResource<T>(load: () => Promise<T>) {
  const data = shallowRef() as Ref<T | undefined>
  const error = ref('')
  const loading = ref(false)
  let latest = 0

  async function reload() {
    const current = ++latest
    loading.value = true
    try {
      const result = await load()
      if (current !== latest) return
      data.value = result
      error.value = ''
    }
    catch (e) {
      if (current === latest) error.value = errorMessage(e)
    }
    finally {
      if (current === latest) loading.value = false
    }
  }

  /** Forget the data, also of a request that is still running */
  function clear() {
    latest++
    data.value = undefined
    error.value = ''
    loading.value = false
  }

  return { data, error, loading, reload, clear }
}

/** Load something now, and again with `reload`. For data of one page, see app/stores for shared data. */
export function useResource<T>(load: () => Promise<T>) {
  const resource = createResource(load)
  resource.reload()
  return resource
}
