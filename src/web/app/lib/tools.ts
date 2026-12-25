import { api } from './api'

export interface MdnsHost { HostName: string, Port: number, IPv4: string[] | null, MacAddr: string[] | null, Model: string, Vendor: string }

export async function listMdnsHosts() {
  return await api.get<MdnsHost[] | null>('/api/mdns/list') ?? []
}
