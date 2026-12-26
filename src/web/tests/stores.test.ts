import { beforeEach, expect, test } from 'bun:test'
import { createPinia, setActivePinia } from 'pinia'
import { useAccessStore } from '@/stores/access'
import { useAcmeStore } from '@/stores/acme'
import { useHostsStore } from '@/stores/hosts'
import { useIngressStore } from '@/stores/ingress'
import { usePluginsStore } from '@/stores/plugins'
import { useSessionStore } from '@/stores/session'

/** What Connector answers, by path. A function gets the parameters of a POST request. */
let answers: Record<string, unknown>
let requests: string[]

Object.assign(globalThis, {
  document: { querySelector: () => null },
  async fetch(url: string, init?: RequestInit) {
    const path = url.split('?')[0]!
    requests.push(`${init?.method ?? 'GET'} ${path}`)
    const answer = answers[path]
    const data = typeof answer === 'function' ? await answer(init?.body) : answer
    return new Response(JSON.stringify(data ?? 'OK'))
  },
})

beforeEach(() => {
  setActivePinia(createPinia())
  answers = {}
  requests = []
})

test('shared data is forgotten on logout', async () => {
  const session = useSessionStore()
  const hosts = useHostsStore()
  answers = { '/api/auth/checkLogin': true, '/api/auth/authEnabled': true, '/api/auth/username': 'admin', '/api/proxy/list': [{ RootOrMatchingDomain: 'a.test' }] }
  await session.check()
  await hosts.loadHosts()
  expect(hosts.names).toEqual(['a.test'])

  await session.logout()
  expect(session.username).toBe('')
  expect(hosts.all).toBeUndefined()
})

test('an answer that arrives after logout is ignored', async () => {
  const session = useSessionStore()
  const hosts = useHostsStore()
  session.authenticated = true
  let respond = (_: unknown) => {}
  answers['/api/proxy/list'] = () => new Promise(resolve => respond = resolve)
  const loading = hosts.loadHosts()
  await Bun.sleep(1)
  session.clear()
  respond([{ RootOrMatchingDomain: 'a.test' }])
  await loading
  expect(hosts.all).toBeUndefined()
})

test('a failed load keeps the data and tells the error', async () => {
  const hosts = useHostsStore()
  answers['/api/proxy/list'] = [{ RootOrMatchingDomain: 'b.test' }, { RootOrMatchingDomain: 'a.test' }]
  await hosts.loadHosts()
  answers['/api/proxy/list'] = { error: 'broken' }
  await hosts.loadHosts()
  expect(hosts.error).toBe('broken')
  expect(hosts.names).toEqual(['a.test', 'b.test'])
})

test('every tag has its own colour', async () => {
  const hosts = useHostsStore()
  answers['/api/proxy/listTags'] = ['mcp', 'home', 'api']
  await hosts.loadTags()
  expect(hosts.tags).toEqual(['api', 'home', 'mcp'])
  expect(new Set(Object.values(hosts.hues)).size).toBe(3)
})

test('a new access rule is found by its ID', async () => {
  const access = useAccessStore()
  const rules = [{ ID: 'default', Name: 'Default' }]
  answers = { '/api/access/list': () => rules, '/api/access/create': () => void rules.push({ ID: 'x1', Name: 'Office' }) }
  await access.load()
  expect(await access.create({ name: 'Office', desc: '', trustProxy: false })).toBe('x1')
  expect(access.options).toContainEqual({ value: 'x1', label: 'Office' })
})

test('the address of a host follows the port and TLS', async () => {
  const ingress = useIngressStore()
  expect(ingress.siteUrl('a.test')).toBe('https://a.test')
  answers = { '/api/proxy/status': { Running: true, Option: { Port: 8080 } }, '/api/cert/tls': false }
  await ingress.load()
  expect(ingress.siteUrl('a.test')).toBe('http://a.test:8080')
})

test('a certificate is not requested without an email', async () => {
  const acme = useAcmeStore()
  answers = { '/api/acme/autoRenew/email': '', '/api/acme/autoRenew/ca': { name: '', url: '', skipTLS: false } }
  expect(acme.requestCertificate(['a.test'])).rejects.toThrow('email')
  await Bun.sleep(5)
  expect(requests).not.toContain('POST /api/acme/obtainCert')
})

test('the plugins are loaded again when a change fails', async () => {
  const store = usePluginsStore()
  answers = { '/api/plugins/enable': { error: 'does not start' }, '/api/plugins/list': [{ Spec: { id: 'p' }, Enabled: false }] }
  expect(store.setEnabled('p', true)).rejects.toThrow('does not start')
  await Bun.sleep(5)
  expect(store.find('p')?.Enabled).toBe(false)
})
