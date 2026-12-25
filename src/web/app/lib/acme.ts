import { api } from './api'

/** Requests to a CA include waiting for DNS changes, so they can take minutes */
export const acmeTimeout = 15 * 60_000

export interface PreferredCA { name: string, url: string, skipTLS: boolean }

export const eabDirectories: Record<string, string> = {
  ZeroSSL: 'https://acme.zerossl.com/v2/DV90',
}

/** Request a certificate with the preferred CA of the ACME page */
export async function requestCertificate(domains: string[], dns = false) {
  const [email, ca] = await Promise.all([
    api.get<string>('/api/acme/autoRenew/email'),
    api.get<PreferredCA>('/api/acme/autoRenew/ca'),
  ])
  if (!email) throw new Error('Set your ACME email on the ACME page first')
  if (ca.name === 'custom' && !ca.url) throw new Error('The URL of the custom ACME server is not set')
  await api.post('/api/acme/obtainCert', {
    domains: domains.join(','),
    filename: domains[0]!.replace('*', '_'),
    email,
    ca: ca.name || 'Let\'s Encrypt',
    caURL: ca.name === 'custom' ? ca.url : '',
    skipTLS: ca.name === 'custom' && ca.skipTLS,
    dns,
  }, acmeTimeout)
}
