import { defineStore } from 'pinia'
import { api } from '@/lib/api'
import { sharedResource } from './resource'

export interface UptimeRecord {
  /** Unix time in seconds */
  Timestamp: number
  ID: string
  Name: string
  URL: string
  Protocol: string
  Online: boolean
  StatusCode: number
  /** Milliseconds */
  Latency: number
}

/** The checks of the upstream servers, by the ID of the upstream. The latest check is the last one. */
export const useUptimeStore = defineStore('uptime', () => {
  const { data: records, error, reload: load } = sharedResource(async () => await api.get<Record<string, UptimeRecord[] | null> | null>('/api/utm/list') ?? {})
  return { records, error, load }
})
