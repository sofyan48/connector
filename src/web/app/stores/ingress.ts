import { defineStore } from 'pinia'
import { computed } from 'vue'
import { api } from '@/lib/api'
import { sharedResource } from './resource'

/** How visitors reach the proxy: whether it runs, its port and TLS */
export const useIngressStore = defineStore('ingress', () => {
  const { data: status, error, reload: loadStatus } = sharedResource(() => api.get<{ Running: boolean, Option: { Port: number } }>('/api/proxy/status'))
  const { data: tls, reload: loadTls } = sharedResource(() => api.get<boolean>('/api/cert/tls'))
  /** Whether this panel is opened through the proxy, so that stopping the proxy cuts it off */
  const { data: proxied, reload: loadProxied } = sharedResource(() => api.get<boolean>('/api/proxy/requestIsProxied'))

  // Undefined until they are loaded
  const running = computed(() => status.value?.Running)
  const port = computed(() => status.value?.Option.Port)

  const load = () => Promise.all([loadStatus(), loadTls()])

  async function setRunning(enable: boolean) {
    try {
      await api.post('/api/proxy/enable', { enable })
    }
    finally {
      await loadStatus()
    }
  }

  async function setPort(incoming: number) {
    await api.post('/api/proxy/setIncoming', { incoming })
    await loadStatus()
  }

  async function setTls(set: boolean) {
    try {
      await api.post('/api/cert/tls', { set })
    }
    finally {
      await loadTls()
    }
  }

  /** The address of a host for a browser */
  function siteUrl(name: string) {
    const suffix = [undefined, 80, 443].includes(port.value) ? '' : `:${port.value}`
    return `${tls.value === false ? 'http' : 'https'}://${name}${suffix}`
  }

  return { status, error, tls, proxied, running, port, load, loadStatus, loadProxied, setRunning, setPort, setTls, siteUrl }
})
