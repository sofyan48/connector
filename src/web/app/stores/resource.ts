import { watch } from 'vue'
import { createResource } from '@/composables/useResource'
import { useSessionStore } from './session'

/**
 * Data of Connector in a store. Nothing is loaded until a page calls `reload`,
 * and it is forgotten on logout, as the next user may not be allowed to see it.
 */
export function sharedResource<T>(load: () => Promise<T>) {
  const resource = createResource(load)
  const session = useSessionStore()
  watch(() => session.authenticated, authenticated => !authenticated && resource.clear(), { flush: 'sync' })
  return resource
}
