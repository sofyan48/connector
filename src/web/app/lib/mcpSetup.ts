import type { AccessToken } from '@/components/extensions/AccessTokens.vue'
import { api, errorMessage } from '@/lib/api'
import type { ProxyHost } from '@/lib/proxy'
import { useAcmeStore } from '@/stores/acme'
import { useHostsStore } from '@/stores/hosts'

export interface McpConnection { ID: string, Username: string, Created: number, LastUsed: number, Expires: number, Ends: number }
export interface McpOAuth { Enabled: boolean, PublicURL: string }
export interface McpState {
  Settings: { Enabled: boolean, Port: number, MaskClientIPs: boolean, OAuth: McpOAuth }
  Path: string
  Running: boolean
  Error: string
  Tokens: AccessToken[] | null
  Hosts: string[]
  ClientID: string
  AuthorizeURL: string
  Connections: McpConnection[] | null
}
export interface McpUser { id: string, username: string, allowedHosts: string[] | null }

/** What is needed so that users can sign in to MCP with a password. Access tokens work without it. */
export interface McpPlan {
  domain: string
  /** Domain of a new login page. Empty to use the one that is already set up */
  loginDomain: string
  /** Created if there is no user yet */
  newUser?: { username: string, password: string }
  certificates: boolean
  /** Saved for certificate requests, if none is set yet */
  email: string
}
export interface SetupStep { title: string, run: () => Promise<unknown> }

const auth = '/api/sso/zorxauth'
const domainPattern = /^[a-z0-9-]+(\.[a-z0-9-]+)+$/
export const cleanDomain = (value: string) => value.trim().toLowerCase().replace(/^https?:\/\//, '').replace(/\/.*$/, '')

/** Why the plan cannot be carried out, or an empty string */
export function planProblem(plan: McpPlan, email: string) {
  if (!domainPattern.test(plan.domain)) return 'Enter a domain for MCP, such as mcp.example.com'
  if (plan.loginDomain && !domainPattern.test(plan.loginDomain)) return 'Enter a domain for the login page, such as auth.example.com'
  if (plan.loginDomain === plan.domain) return 'The login page needs a different domain than MCP'
  if (plan.newUser && (!plan.newUser.username.trim() || !plan.newUser.password)) return 'Enter a username and password for the new user'
  if (plan.certificates && !email && !plan.email.trim()) return 'Enter an email address for the certificates'
  return ''
}

/** The domain that clients connect to, or an empty string if MCP is only reachable on this server */
export function domainOf({ Hosts, Settings: { OAuth } }: McpState) {
  const domain = URL.parse(OAuth.PublicURL)?.hostname ?? ''
  // With OAuth, the address can also be one of a tunnel, without a host
  return domain && (OAuth.Enabled || Hosts.includes(domain)) ? domain : Hosts[0] ?? ''
}

/** Parameters to save the settings. All of them are sent, as the API replaces them. */
export function mcpParams({ Enabled, Port, MaskClientIPs, OAuth }: McpState['Settings']) {
  return {
    enabled: Enabled,
    port: Port,
    mask: MaskClientIPs,
    oauth: OAuth.Enabled,
    publicURL: OAuth.PublicURL,
  }
}

const serves = (host: ProxyHost, domain: string) => [host.RootOrMatchingDomain, ...host.MatchingDomainAlias ?? []].some(name => name.toLowerCase() === domain)

/**
 * The steps that carry out a plan, in an order where each one only needs those before it.
 * All of them can run again after a failure, as they skip what is already done.
 * The server moves the MCP host from the old port to the one in the settings when MCP is turned on.
 */
export function setupSteps(plan: McpPlan, state: McpState, oldPort = state.Settings.Port): SetupStep[] {
  const hosts = useHostsStore()
  const acme = useAcmeStore()
  const steps: SetupStep[] = []
  const { Settings } = state

  async function addHost(domain: string, port: number, tags: string) {
    await hosts.loadHosts()
    if (hosts.error) throw new Error(hosts.error)
    const existing = hosts.all?.find(host => serves(host, domain))
    if (!existing) {
      // No login, as the target checks the visitor itself. No uptime monitor, as it would report the target when it is turned off.
      await hosts.add({ rootname: domain, ep: `127.0.0.1:${port}`, tls: false, access: 'default', tags, enableUtm: false })
      return
    }
    const targets = (existing.ActiveOrigins ?? []).map(origin => origin.OriginIpOrDomain)
    const ports = tags === 'mcp' ? [port, oldPort] : [port]
    if (!targets.some(target => ports.some(value => [`127.0.0.1:${value}`, `localhost:${value}`].includes(target)))) throw new Error(`${domain} is already used by another host. Choose a different domain.`)
    if (existing.Disabled) throw new Error(`The host ${domain} is disabled. Enable it in the host list first.`)
  }
  async function addCertificate(domain: string) {
    const [{ domain_key_pair: names }, certificates] = await Promise.all([
      api.get<{ domain_key_pair: Record<string, string> }>('/api/cert/resolve', { domain }),
      api.get<{ Filename: string, RemainingDays: number, IsFallback: boolean }[] | null>('/api/cert/list', { date: true }),
    ])
    // The fallback certificate is for other domains
    const current = certificates?.find(({ Filename }) => Filename === names[domain])
    if (current && !current.IsFallback && current.RemainingDays > 0) return
    await acme.load()
    if (!acme.email) await acme.saveEmail(plan.email)
    await acme.requestCertificate([domain])
  }

  let gatewayPort = 0
  steps.push({
    title: 'Start the login page',
    async run() {
      const gateway = await api.get<{ gatewayEnabled: boolean, isRunning: boolean, gatewayPort: number }>(`${auth}/gateway`)
      gatewayPort = gateway.gatewayPort || 5489
      if (gateway.gatewayEnabled && gateway.isRunning) return
      try {
        await api.post(`${auth}/gateway`, { gatewayEnabled: true, gatewayPort })
      }
      catch (e) {
        throw new Error(`${errorMessage(e)}. Its port is in SSO / OAuth2, tab Connector Auth.`)
      }
    },
  })
  if (plan.loginDomain) steps.push({ title: `Add the host ${plan.loginDomain}`, run: () => addHost(plan.loginDomain, gatewayPort, 'login') })
  steps.push({ title: `Add the host ${plan.domain}`, run: () => addHost(plan.domain, Settings.Port, 'mcp') })
  if (plan.certificates) {
    for (const domain of plan.loginDomain ? [plan.loginDomain, plan.domain] : [plan.domain])
      steps.push({ title: `Get a certificate for ${domain}`, run: () => addCertificate(domain) })
  }
  if (plan.loginDomain) {
    steps.push({
      title: 'Set the login address',
      async run() {
        // This API replaces all settings, so the others are sent back unchanged
        const provider = await api.get<Record<string, string | number | boolean>>(`${auth}/provider`)
        await api.post(`${auth}/provider`, { ...provider, ssoRedirectURL: `https://${plan.loginDomain}` })
      },
    })
  }
  const { newUser } = plan
  const oldDomain = URL.parse(Settings.OAuth.PublicURL)?.hostname
  // Late, so that the domain does not change anymore after a failure
  if (newUser) {
    steps.push({
      title: `Create the user ${newUser.username.trim()}`,
      async run() {
        const name = newUser.username.trim()
        const users = await api.get<McpUser[] | null>(`${auth}/users/list`)
        // Created by the last try
        if (users?.some(user => user.username.toLowerCase() === name.toLowerCase())) return
        // No access to other hosts, as an empty list would allow all of them
        await api.post(`${auth}/users/create`, { username: name, password: newUser.password, useGroupPolicy: false, allowedHosts: plan.domain })
      },
    })
  }
  else if (oldDomain && oldDomain !== plan.domain) {
    steps.push({
      title: 'Move the access of users to the new domain',
      async run() {
        for (const { username, allowedHosts } of await api.get<McpUser[] | null>(`${auth}/users/list`) ?? []) {
          if (allowedHosts?.includes(oldDomain)) await api.post(`${auth}/users/update`, { username, allowedHosts: allowedHosts.map(host => host === oldDomain ? plan.domain : host).join(', ') })
        }
      },
    })
  }
  steps.push({
    title: 'Turn on MCP',
    run: () => api.post('/api/mcp/set', {
      ...mcpParams(Settings),
      enabled: true,
      oauth: true,
      // An address that stays the same can have a port
      publicURL: URL.parse(Settings.OAuth.PublicURL)?.hostname === plan.domain ? Settings.OAuth.PublicURL : `https://${plan.domain}`,
    }),
  })
  return steps
}
