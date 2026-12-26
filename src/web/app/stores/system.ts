import { defineStore } from 'pinia'
import { api } from '@/lib/api'
import { sharedResource } from './resource'

interface SystemInfo {
  Version: string
  NodeUUID: string
  Development: boolean
  /** Unix time in seconds */
  BootTime: number
  EnableSshLoopback: boolean
}

/** This installation of Connector */
export const useSystemStore = defineStore('system', () => {
  const { data: info, error, reload: load } = sharedResource(() => api.get<SystemInfo>('/api/info/x'))
  return { info, error, load }
})
