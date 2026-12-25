import type { Ref } from 'vue'
import { ref, shallowRef } from 'vue'
import { errorMessage } from '@/lib/api'

/** Load something now, and again with `reload` */
export function useResource<T>(load: () => Promise<T>) {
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
  reload()

  return { data, error, loading, reload }
}
