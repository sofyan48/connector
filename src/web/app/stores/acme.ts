import { defineStore } from 'pinia'
import { computed } from 'vue'
import { acmeTimeout, defaultCA } from '@/lib/acme'
import { api } from '@/lib/api'
import { sharedResource } from './resource'

export interface PreferredCA { name: string, url: string, skipTLS: boolean }

/** The email and certificate authority that all certificate requests use */
export const useAcmeStore = defineStore('acme', () => {
  const { data: settings, error, reload } = sharedResource(async () => {
    const [email, ca] = await Promise.all([
      api.get<string>('/api/acme/autoRenew/email'),
      api.get<PreferredCA>('/api/acme/autoRenew/ca'),
    ])
    return { email, ca: { ...ca, name: ca.name || defaultCA } }
  })
  const email = computed(() => settings.value?.email ?? '')

  /** Unlike other stores, this throws when it fails, as no certificate can be requested then */
  async function load() {
    await reload()
    if (!settings.value || error.value) throw new Error(error.value || 'The ACME settings could not be loaded')
    return settings.value
  }

  async function saveEmail(value: string) {
    await api.post('/api/acme/autoRenew/email', { set: value.trim() })
    await load()
  }
  async function saveCA({ name, url, skipTLS }: PreferredCA) {
    const custom = name === 'custom'
    await api.post('/api/acme/autoRenew/ca', { set: name, customURL: custom ? url.trim() : '', skipTLS: custom && skipTLS })
    await load()
  }

  /** Request a certificate with the settings of the ACME page. Without `dns`, an existing one keeps its kind of challenge. */
  async function requestCertificate(domains: string[], dns?: boolean) {
    const { email, ca } = await load()
    const custom = ca.name === 'custom'
    if (!email) throw new Error('Set your ACME email on the ACME page first')
    if (custom && !ca.url) throw new Error('The URL of the custom ACME server is not set')
    await api.post('/api/acme/obtainCert', {
      domains: domains.join(','),
      filename: domains[0]!.replace('*', '_'),
      email,
      ca: ca.name,
      caURL: custom ? ca.url : '',
      skipTLS: custom && ca.skipTLS,
      dns,
    }, acmeTimeout)
  }

  return { settings, error, email, load, saveEmail, saveCA, requestCertificate }
})
