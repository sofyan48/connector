import { defineStore } from 'pinia'
import { computed } from 'vue'
import { api } from '@/lib/api'
import type { AccessRule } from '@/lib/proxy'
import { sharedResource } from './resource'

interface AccessRuleValues { name: string, desc: string, trustProxy: boolean }

/** The access rules that hosts and stream proxies can use */
export const useAccessStore = defineStore('access', () => {
  const { data: rules, error, reload: load } = sharedResource(() => api.get<AccessRule[]>('/api/access/list'))
  const options = computed(() => (rules.value ?? [{ ID: 'default', Name: 'Default' }]).map(rule => ({ value: rule.ID, label: rule.Name })))

  const find = (id: string) => rules.value?.find(rule => rule.ID === id)

  /** Returns the ID of the new rule */
  async function create(values: AccessRuleValues) {
    const known = new Set(rules.value?.map(rule => rule.ID))
    await api.post('/api/access/create', { ...values })
    await load()
    return rules.value?.find(rule => !known.has(rule.ID))?.ID
  }

  async function update(id: string, { name, desc, trustProxy }: AccessRuleValues) {
    try {
      await api.post('/api/access/update', { id, name, desc })
      await api.post('/api/whitelist/trustProxy', { id, enable: trustProxy })
    }
    finally {
      await load()
    }
  }

  async function remove(id: string) {
    await api.post('/api/access/remove', { id })
    await load()
  }

  return { rules, error, options, load, find, create, update, remove }
})
