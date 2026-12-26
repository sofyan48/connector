import { defineStore } from 'pinia'
import { computed } from 'vue'
import type { Params } from '@/lib/api'
import { api } from '@/lib/api'
import type { ProxyHost } from '@/lib/proxy'
import { tagHues } from '@/lib/tags'
import { sharedResource } from './resource'

/** All hosts and their tags. The list of hosts loads its rows page by page instead, with usePagedList. */
export const useHostsStore = defineStore('hosts', () => {
  const { data: all, error, reload: loadHosts } = sharedResource(async () => {
    const hosts = await api.post<ProxyHost[] | null>('/api/proxy/list', { type: 'host' })
    return (hosts ?? []).sort((a, b) => a.RootOrMatchingDomain.localeCompare(b.RootOrMatchingDomain))
  })
  const { data: tags, reload: loadTags } = sharedResource(async () => (await api.get<string[] | null>('/api/proxy/listTags') ?? []).sort())

  const names = computed(() => (all.value ?? []).map(host => host.RootOrMatchingDomain))
  const hues = computed(() => tagHues(tags.value ?? []))

  const load = () => Promise.all([loadHosts(), loadTags()])
  const find = (name: string) => all.value?.find(host => host.RootOrMatchingDomain === name)

  async function add(params: Params) {
    await api.post('/api/proxy/add', { type: 'host', ...params })
  }
  async function setEnabled(name: string, enable: boolean) {
    await api.post('/api/proxy/toggle', { ep: name, enable })
  }
  async function remove(name: string) {
    await api.post('/api/proxy/del', { ep: name })
  }

  return { all, error, names, tags, hues, load, loadHosts, loadTags, find, add, setEnabled, remove }
})
