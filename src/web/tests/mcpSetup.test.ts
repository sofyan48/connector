import { beforeEach, expect, test } from 'bun:test'
import { createPinia, setActivePinia } from 'pinia'
import type { McpOAuth, McpPlan, McpState } from '@/lib/mcpSetup'
import { cleanDomain, domainOf, planProblem, setupSteps } from '@/lib/mcpSetup'

let answers: Record<string, unknown>
let posts: { path: string, body: Record<string, string> }[]

const state: McpState = {
  Settings: { Enabled: false, Port: 5490, MaskClientIPs: true, OAuth: { Enabled: false, PublicURL: '' } },
  Path: '/mcp', Running: false, Error: '', Tokens: [], Hosts: [], ClientID: '', AuthorizeURL: '', Connections: [],
}
const plan = (changes: Partial<McpPlan> = {}): McpPlan => ({
  domain: 'mcp.test.com', loginDomain: 'auth.test.com', certificates: true, email: 'a@test.com', ...changes,
})
const host = (name: string, target: string) => ({ RootOrMatchingDomain: name, MatchingDomainAlias: [], ActiveOrigins: [{ OriginIpOrDomain: target }], Disabled: false })

beforeEach(() => {
  setActivePinia(createPinia())
  posts = []
  answers = {
    '/api/sso/zorxauth/gateway': { gatewayEnabled: false, isRunning: false, gatewayPort: 5489 },
    '/api/sso/zorxauth/provider': { ssoRedirectURL: '', cookieName: 'custom', cookieDuration: 60 },
    '/api/proxy/list': [],
    '/api/cert/resolve': { domain_key_pair: {} },
    '/api/cert/list': [],
    '/api/acme/autoRenew/email': 'a@test.com',
    '/api/acme/autoRenew/ca': { name: '', url: '', skipTLS: false },
  }
  Object.assign(globalThis, {
    document: { querySelector: () => null },
    async fetch(url: string, init?: RequestInit) {
      const path = url.split('?')[0]!
      const isPost = init?.method === 'POST'
      if (isPost) posts.push({ path, body: Object.fromEntries(new URLSearchParams(String(init.body))) })
      const answer = answers[path]
      // Most paths answer a POST request with OK, except for those that only take POST requests
      const data = isPost && path !== '/api/proxy/list' && !(answer as { error?: string })?.error ? 'OK' : answer
      return new Response(JSON.stringify(data ?? 'OK'))
    },
  })
})

async function runAll(chosen: McpPlan, current = state) {
  for (const step of setupSteps(chosen, current)) await step.run()
}
const withOAuth = (changes: Partial<McpOAuth>): McpState => ({ ...state, Settings: { ...state.Settings, OAuth: { ...state.Settings.OAuth, ...changes } } })
const changes = () => posts.filter(({ path }) => path !== '/api/proxy/list')

test('the full setup turns on MCP last', async () => {
  await runAll(plan())
  expect(changes().map(({ path }) => path)).toEqual([
    '/api/sso/zorxauth/gateway', '/api/proxy/add', '/api/proxy/add', '/api/acme/obtainCert', '/api/acme/obtainCert', '/api/sso/zorxauth/provider', '/api/mcp/set',
  ])
  expect(changes()[1]!.body).toMatchObject({ rootname: 'auth.test.com', ep: '127.0.0.1:5489' })
  expect(changes()[5]!.body).toMatchObject({ ssoRedirectURL: 'https://auth.test.com', cookieName: 'custom', cookieDuration: '60' })
  expect(changes()[6]!.body).toMatchObject({ enabled: 'true', oauth: 'true', publicURL: 'https://mcp.test.com' })
})

test('what exists already is kept', async () => {
  answers['/api/sso/zorxauth/gateway'] = { gatewayEnabled: true, isRunning: true, gatewayPort: 5489 }
  answers['/api/proxy/list'] = [host('mcp.test.com', 'localhost:5490')]
  answers['/api/cert/resolve'] = { domain_key_pair: { 'mcp.test.com': 'wild' } }
  answers['/api/cert/list'] = [{ Filename: 'wild', RemainingDays: 50, IsFallback: false }]
  await runAll(plan({ loginDomain: '' }))
  expect(changes().map(({ path }) => path)).toEqual(['/api/mcp/set'])
})

test('a host that still leads to the old port is kept, as the server moves it', async () => {
  answers['/api/proxy/list'] = [host('mcp.test.com', '127.0.0.1:5490')]
  const moved = { ...state, Settings: { ...state.Settings, Port: 6000 } }
  const run = async (oldPort?: number) => {
    for (const step of setupSteps(plan({ loginDomain: '', certificates: false }), moved, oldPort)) await step.run()
  }
  answers['/api/sso/zorxauth/gateway'] = { gatewayEnabled: true, isRunning: true, gatewayPort: 5489 }
  await run(5490)
  expect(changes().map(({ path, body }) => [path, body.port])).toEqual([['/api/mcp/set', '6000']])
  expect(run()).rejects.toThrow('already used')
})

test('a fallback certificate does not count', async () => {
  answers['/api/cert/resolve'] = { domain_key_pair: { 'mcp.test.com': 'other' } }
  answers['/api/cert/list'] = [{ Filename: 'other', RemainingDays: 50, IsFallback: true }]
  await runAll(plan())
  expect(posts.some(({ path }) => path === '/api/acme/obtainCert')).toBe(true)
})

test('a domain of another host is not taken over, and MCP stays off', async () => {
  answers['/api/proxy/list'] = [host('mcp.test.com', '10.0.0.5:80')]
  expect(runAll(plan({ newUser: { username: 'ana', password: 'pw' } }))).rejects.toThrow('already used')
  await Bun.sleep(20)
  // The user would keep access to that host
  expect(posts.some(({ path }) => path.endsWith('/users/create'))).toBe(false)
  expect(posts.some(({ path }) => path === '/api/mcp/set')).toBe(false)
})

test('a new user can only open the MCP host', async () => {
  answers['/api/sso/zorxauth/users/list'] = []
  await runAll(plan({ newUser: { username: 'ana', password: 'pw' }, certificates: false }))
  expect(posts.find(({ path }) => path.endsWith('/users/create'))!.body.allowedHosts).toBe('mcp.test.com')
})

test('the domain is the one that clients use', () => {
  // Left over from a login that was turned off
  expect(domainOf(withOAuth({ PublicURL: 'https://old.test.com' }))).toBe('')
  expect(domainOf(state)).toBe('')
  expect(domainOf({ ...state, Hosts: ['a.test.com'] })).toBe('a.test.com')
  expect(domainOf({ ...withOAuth({ PublicURL: 'https://b.test.com' }), Hosts: ['a.test.com', 'b.test.com'] })).toBe('b.test.com')
  expect(domainOf({ ...withOAuth({ PublicURL: 'https://old.test.com' }), Hosts: ['a.test.com'] })).toBe('a.test.com')
  expect(domainOf(withOAuth({ Enabled: true, PublicURL: 'https://tunnel.test.com' }))).toBe('tunnel.test.com')
})

test('users keep their access when the domain changes', async () => {
  answers['/api/sso/zorxauth/users/list'] = [{ id: '1', username: 'ana', allowedHosts: ['a.test.com', 'old.test.com'] }, { id: '2', username: 'bob', allowedHosts: null }]
  await runAll(plan({ certificates: false }), withOAuth({ PublicURL: 'https://old.test.com' }))
  expect(posts.filter(({ path }) => path.endsWith('/users/update')).map(({ body }) => body)).toEqual([{ username: 'ana', allowedHosts: 'a.test.com, mcp.test.com' }])
})

test('problems are found before anything changes', () => {
  expect(cleanDomain(' https://MCP.test.com/mcp ')).toBe('mcp.test.com')
  expect(planProblem(plan(), '')).toBe('')
  expect(planProblem(plan({ domain: 'x' }), '')).toContain('domain for MCP')
  expect(planProblem(plan({ loginDomain: 'mcp.test.com' }), '')).toContain('different domain')
  expect(planProblem(plan({ newUser: { username: 'ana', password: '' } }), '')).toContain('password')
  expect(planProblem(plan({ email: '' }), '')).toContain('email')
})
