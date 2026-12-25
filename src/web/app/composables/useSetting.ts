import type { Ref, WritableComputedRef } from 'vue'
import { computed, ref } from 'vue'
import { run } from '@/lib/action'
import { api, errorMessage } from '@/lib/api'

export interface Setting<T> {
  value: WritableComputedRef<T>
  error: Ref<string>
  set: (value: T) => Promise<boolean>
  reload: () => Promise<void>
}

/**
 * A setting that Connector reads with GET and changes with POST on the same path.
 * Assigning `value` saves it at once, and restores the old value when that fails.
 */
export function useSetting(path: string, param: string, initial: boolean, saved?: string): Setting<boolean>
export function useSetting(path: string, param: string, initial: string, saved?: string): Setting<string>
export function useSetting<T extends string | boolean>(path: string, param: string, initial: T, saved = 'Setting updated'): Setting<T> {
  const current = ref(initial) as Ref<T>
  const error = ref('')

  async function reload() {
    try {
      current.value = await api.get<T>(path)
      error.value = ''
    }
    catch (e) {
      error.value = errorMessage(e)
    }
  }
  async function set(value: T) {
    const old = current.value
    current.value = value
    const done = await run(() => api.post(path, { [param]: value }), saved)
    if (!done) current.value = old
    return done
  }
  reload()

  const value = computed({ get: () => current.value, set: (v) => { void set(v) } })
  return { value, error, set, reload }
}
