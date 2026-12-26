import { defineStore } from 'pinia'
import { api } from '@/lib/api'
import { sharedResource } from './resource'

export interface ClientCA {
  Name: string
  Subject: string
  CertCount: number
  IsCA: boolean
  /** Unix time in seconds */
  NotAfter: number
  Expired: boolean
  Fingerprint: string
  UsedBy: string[] | null
}

/** The CAs whose client certificates a host can ask for (mTLS) */
export const useClientCAsStore = defineStore('clientCAs', () => {
  const { data: cas, error, reload: load } = sharedResource(async () => await api.get<ClientCA[] | null>('/api/mtls/list') ?? [])

  async function add(name: string, pem: string) {
    await api.post('/api/mtls/add', { name, pem })
    await load()
  }
  async function remove(name: string) {
    await api.post('/api/mtls/remove', { name })
    await load()
  }

  return { cas, error, load, add, remove }
})
