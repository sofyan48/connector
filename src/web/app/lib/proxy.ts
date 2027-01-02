import { api } from './api'

export interface Upstream {
  OriginIpOrDomain: string
  RequireTLS: boolean
  SkipCertValidations: boolean
  SkipWebSocketOriginCheck: boolean
  Weight: number
  MaxConn: number
  /** Milliseconds */
  RespTimeout: number
  DisableKeepAlive: boolean
}

export interface VirtualDirectory {
  MatchingPath: string
  Domain: string
  RequireTLS: boolean
  SkipCertValidations: boolean
  Disabled: boolean
  BlockAccess: boolean
  BlockStatusCode: number
}

export interface WAFRule {
  priority: number
  description?: string
  match: { expr?: { expression: string }, versionedExpr?: string, config?: { srcIpRanges: string[] } }
  action: string
  preview: boolean
}

export interface ProxyHost {
  RootOrMatchingDomain: string
  MatchingDomainAlias: string[] | null
  ActiveOrigins: Upstream[] | null
  InactiveOrigins: Upstream[] | null
  UseStickySession: boolean
  /** Empty means random */
  LoadBalanceAlgorithm: string
  Disabled: boolean
  ListeningPorts: string[] | null
  BypassGlobalTLS: boolean
  EnableConnectSupport: boolean
  EnableUpgradeForwarding: boolean
  TlsOptions: {
    DisableSNI: boolean
    DisableLegacyCertificateMatching: boolean
    EnableAutoHTTPS: boolean
    MTLSMode: string
    MTLSCAs: string[] | null
    MTLSBypassAuth: boolean
  } | null
  VirtualDirectories: VirtualDirectory[] | null
  DisableWebSocket: boolean
  WebsocketTimeout: number
  EnableTimeoutRefreshOnActivity: boolean
  EnableWebsocketRawForwarding: boolean
  AuthenticationProvider: { AuthMethod: number } | null
  RequireRateLimit: boolean
  RateLimit: number
  RequireCaptcha: boolean
  CaptchaConfig: {
    Provider: number
    SiteKey: string
    SecretKey: string
    SessionDuration: number
    RecaptchaVersion: string
    RecaptchaScore: number
    ProtectedPathPrefixes: string[] | null
  } | null
  DisableUptimeMonitor: boolean
  UptimeMonitorURI: string
  UptimeMonitorMethod: string
  UptimeMonitorInterval: number
  UptimeMonitorMaxRecords: number
  DisableAutoFallback: boolean
  DisableLogging: boolean
  DisableErrorRequestLogging: boolean
  DisableSuccRequestLogging: boolean
  DisableStatisticCollection: boolean
  DisableErrorStatistic: boolean
  DisableSuccStatistic: boolean
  BlockCommonExploits: boolean
  BlockAICrawlers: boolean
  MitigationAction: number
  WAFRules: WAFRule[] | null
  AllowedMethods: string[] | null
  DisableChunkedTransferEncoding: boolean
  ForceHTTP11: boolean
  AccessFilterUUID: string
  Tags: string[] | null
}

export interface AccessRule {
  ID: string
  Name: string
  Desc: string
  BlacklistEnabled: boolean
  WhitelistEnabled: boolean
  TrustProxyHeadersOnly: boolean
}

export interface Credential { username: string, password: string }

export function hostPath(name: string, tab = '') {
  return `/hosts/${encodeURIComponent(name)}${tab && `/${tab}`}`
}

export const authMethods = [
  { value: 0, label: 'None (anyone can access)' },
  { value: 1, label: 'Basic Auth' },
  { value: 2, label: 'Forward Auth' },
  { value: 3, label: 'OAuth2' },
  { value: 4, label: 'Connector Auth' },
]

export const loadBalanceAlgorithms = [
  { value: 'random', label: 'Random', description: 'Every request goes to an upstream picked at random' },
  { value: 'round-robin', label: 'Round robin', description: 'The upstreams take turns' },
  { value: 'least-connections', label: 'Least connections', description: 'The upstream with the fewest requests in progress is next. Good for WebSockets, uploads and slow requests' },
]

export const mitigationActions = [
  { value: 0, label: '404 Not Found' },
  { value: 1, label: '403 Forbidden' },
  { value: 2, label: '400 Bad Request' },
  { value: 3, label: 'Drop connection' },
  { value: 4, label: 'CAPTCHA challenge' },
]

// From the IANA HTTP Method Registry, the only methods Connector accepts
export const httpMethods = [
  'GET', 'HEAD', 'POST', 'PUT', 'PATCH', 'DELETE', 'OPTIONS', 'CONNECT', 'TRACE',
  'ACL', 'BASELINE-CONTROL', 'BIND', 'CHECKIN', 'CHECKOUT', 'COPY', 'LABEL', 'LINK',
  'LOCK', 'MERGE', 'MKACTIVITY', 'MKCALENDAR', 'MKCOL', 'MKREDIRECTREF', 'MKWORKSPACE',
  'MOVE', 'ORDERPATCH', 'PROPFIND', 'PROPPATCH', 'QUERY', 'REBIND', 'REPORT', 'SEARCH',
  'UNBIND', 'UNCHECKOUT', 'UNLINK', 'UNLOCK', 'UPDATE', 'UPDATEREDIRECTREF', 'VERSION-CONTROL',
]

/** Split "a, b" into its parts */
export function splitList(text: string, separator: string | RegExp = ',') {
  return text.split(separator).map(part => part.trim()).filter(Boolean)
}

export interface TargetCheck { target: string, tls?: boolean, selfSigned?: boolean }

/** Remove the scheme of a target address. It tells whether the target uses TLS. */
export function splitTarget(input: string): TargetCheck {
  const scheme = /^(https?):\/\//i.exec(input.trim())
  const target = input.trim().slice(scheme?.[0].length ?? 0)
  return scheme ? { target, tls: scheme[1]!.toLowerCase() === 'https' } : { target }
}

/** Like splitTarget, and also ask the target whether it uses TLS */
export async function checkTarget(input: string): Promise<TargetCheck> {
  const result = splitTarget(input)
  const { target } = result
  if (!target) return result
  try {
    const found = await api.post<{ protocol: string, selfsign: boolean }>('/api/proxy/tlscheck', { url: target, selfsignchk: true })
    result.tls = found.protocol === 'https'
    result.selfSigned = found.selfsign
  }
  catch {
    // The target may be offline for now
  }
  return result
}

/** The settings that /api/proxy/edit saves together */
export function toHostForm(host: ProxyHost) {
  const captcha = host.CaptchaConfig
  return {
    ss: host.UseStickySession,
    lbAlgorithm: host.LoadBalanceAlgorithm || 'random',
    monitorUptime: !host.DisableUptimeMonitor,
    utmURI: host.UptimeMonitorURI ?? '',
    utmMethod: host.UptimeMonitorMethod || 'GET',
    utmInterval: host.UptimeMonitorInterval || '' as number | string,
    utmMaxRecords: host.UptimeMonitorMaxRecords || '' as number | string,
    dAutoFallback: host.DisableAutoFallback,
    bpgtls: host.BypassGlobalTLS,
    enableConnectSupport: host.EnableConnectSupport,
    enableUpgradeForwarding: host.EnableUpgradeForwarding,
    authprovider: host.AuthenticationProvider?.AuthMethod ?? 0,
    rate: host.RequireRateLimit,
    ratenum: host.RateLimit || 100 as number | string,
    dChunkedEnc: host.DisableChunkedTransferEncoding,
    forceHTTP11: host.ForceHTTP11,
    enableWebSocket: !host.DisableWebSocket,
    websocketTimeout: host.WebsocketTimeout ?? 0 as number | string,
    enableTimeoutRefreshOnActivity: host.EnableTimeoutRefreshOnActivity,
    enableWebsocketRawForwarding: host.EnableWebsocketRawForwarding,
    dLogging: host.DisableLogging,
    dErrorLogging: host.DisableErrorRequestLogging,
    dSuccLogging: host.DisableSuccRequestLogging,
    dStatisticCollection: host.DisableStatisticCollection,
    dErrorStatistic: host.DisableErrorStatistic,
    dSuccStatistic: host.DisableSuccStatistic,
    blockCommonExploits: host.BlockCommonExploits,
    blockAICrawlers: host.BlockAICrawlers,
    mitigationAction: host.MitigationAction ?? 0,
    allowedMethods: (host.AllowedMethods ?? []).join(', '),
    captcha: host.RequireCaptcha,
    captchaProvider: captcha?.Provider ?? 0,
    captchaSiteKey: captcha?.SiteKey ?? '',
    captchaSecretKey: captcha?.SecretKey ?? '',
    captchaSessionDuration: captcha?.SessionDuration || 3600 as number | string,
    captchaRecaptchaVersion: captcha?.RecaptchaVersion || 'v2',
    captchaRecaptchaScore: captcha?.RecaptchaScore || 0.5 as number | string,
    captchaPathPrefixes: (captcha?.ProtectedPathPrefixes ?? []).join('\n'),
  }
}
export type HostForm = ReturnType<typeof toHostForm>

/** Numbers as text inputs give them. Anything else than a positive number is 0, "use the default". */
function count(value: number | string) {
  return Math.max(Math.trunc(Number(value)) || 0, 0)
}

export async function saveHostForm(host: ProxyHost, form: HostForm) {
  const methods = splitList(form.allowedMethods.toUpperCase(), /[\s,]+/)
  const unknown = methods.filter(method => !httpMethods.includes(method))
  if (unknown.length) throw new Error(`Unsupported HTTP method: ${unknown.join(', ')}`)

  const { monitorUptime, enableWebSocket, ...rest } = form
  await api.post('/api/proxy/edit', {
    ...rest,
    type: 'host',
    rootname: host.RootOrMatchingDomain,
    tags: (host.Tags ?? []).join(','),
    dutm: !monitorUptime,
    disableWebSocket: !enableWebSocket,
    utmURI: form.utmURI.trim(),
    utmInterval: count(form.utmInterval),
    utmMaxRecords: count(form.utmMaxRecords),
    websocketTimeout: count(form.websocketTimeout),
    ratenum: count(form.ratenum),
    allowedMethods: methods.join(','),
  })
}
