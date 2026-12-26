import { defineStore } from 'pinia'
import { api } from '@/lib/api'
import type { Plugin } from '@/lib/plugins'
import { pluginTimeout } from '@/lib/plugins'
import { sharedResource } from './resource'

/** The installed plugins. The menu shows them too, so it follows every change. */
export const usePluginsStore = defineStore('plugins', () => {
  const { data: plugins, error, reload: load } = sharedResource(async () => await api.get<Plugin[] | null>('/api/plugins/list') ?? [])

  const find = (id: string) => plugins.value?.find(plugin => plugin.Spec.id === id)

  /** The list is loaded after a failure too, as the plugin may have stopped */
  async function change(path: string, params: Record<string, string>) {
    try {
      await api.post(`/api/plugins/${path}`, params, pluginTimeout)
    }
    finally {
      await load()
    }
  }
  const setEnabled = (id: string, enable: boolean) => change(enable ? 'enable' : 'disable', { plugin_id: id })
  const rebuild = (id: string) => change('rebuild', { plugin_id: id })
  const install = (id: string) => change('store/install', { pluginID: id })
  const update = (id: string) => change('store/update', { pluginID: id })
  const uninstall = (id: string) => change('store/uninstall', { pluginID: id })

  return { plugins, error, load, find, setEnabled, rebuild, install, update, uninstall }
})
