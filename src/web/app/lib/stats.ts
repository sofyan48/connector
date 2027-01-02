import { countryName } from './format'
import { parseUserAgent } from './userAgent'

/** Only endpoints have a host */
export interface RankedItem { Key: string, Count: number, Host?: string }
export interface RankedList { Items: RankedItem[] | null, Total: number, Distinct: number }
export interface PeriodTotals { TotalRequest: number, UniqueVisitors: number, Success: number, Redirect: number, Blocked: number, Error: number }
export interface TrendPoint { Label: string, Total: number, Blocked: number, Error: number, AvgMs: number | null, P95Ms: number | null }
export interface Dashboard {
  Start: string
  End: string
  PrevStart: string
  PrevEnd: string
  Days: number
  Granularity: string
  Current: PeriodTotals
  Previous: PeriodTotals
  /** Blocked requests by the feature that rejected them, see blockedSources */
  BlockedBy: Record<string, number>
  Trend: TrendPoint[] | null
  Latency: { Count: number, AvgMs: number, P50Ms: number, P95Ms: number, P99Ms: number }
  Users: { Returning: number, New: number, Bots: number }
  TrafficSources: { Direct: number, Search: number, Referral: number, Internal: number }
  IPVersions: { IPv4: number, IPv6: number }
  Applications: RankedList
  Domains: RankedList
  Upstreams: RankedList
  Endpoints: RankedList
  Referrers: RankedList
  Countries: RankedList
  Methods: RankedList
  StatusCodes: RankedList
  FileTypes: RankedList
  ClientIPs: RankedList
  ForwardTypes: RankedList
  UserAgents: RankedList
}

/** Features that reject requests. The first ones are always shown, the rest only when they blocked something */
export const blockedSources: { key: string, label: string, always?: boolean }[] = [
  { key: 'scan', label: 'Scan protection', always: true },
  { key: 'waf', label: 'WAF rules', always: true },
  { key: 'exploit', label: 'Exploit checks', always: true },
  { key: 'ratelimit', label: 'Rate limits' },
  { key: 'access', label: 'Access rules' },
  { key: 'captcha', label: 'CAPTCHA' },
  { key: 'mtls', label: 'Client certificates' },
  { key: 'plugin', label: 'Plugins' },
  { key: 'vdir', label: 'Virtual directories' },
  { key: 'defaultsite', label: 'Default site' },
]

export const maxRangeDays = 400

export function dateKey(date: Date) {
  return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}
/** Local midnight of a day such as 2026-01-31 */
export function parseDate(key: string) {
  const [year, month, day] = key.replaceAll('_', '-').split('-').map(Number)
  return new Date(year!, month! - 1, day!)
}
function daysAgo(days: number) {
  const date = new Date()
  return dateKey(new Date(date.getFullYear(), date.getMonth(), date.getDate() - days))
}
export function daysBetween(start: string, end: string) {
  return Math.round((parseDate(end).getTime() - parseDate(start).getTime()) / 86_400_000) + 1
}

export const ranges = [
  { value: 'today', label: 'Today' },
  { value: 'yesterday', label: 'Yesterday' },
  { value: '7d', label: 'Last 7 days' },
  { value: '30d', label: 'Last 30 days' },
  { value: '90d', label: 'Last 90 days' },
  { value: 'thismonth', label: 'This month' },
  { value: 'lastmonth', label: 'Last month' },
  { value: 'custom', label: 'Custom range' },
]
/** First and last day of a preset */
export function rangeDates(range: string): [string, string] {
  const now = new Date()
  const today = dateKey(now)
  switch (range) {
    case 'today': return [today, today]
    case 'yesterday': return [daysAgo(1), daysAgo(1)]
    case '7d': return [daysAgo(6), today]
    case '90d': return [daysAgo(89), today]
    case 'thismonth': return [dateKey(new Date(now.getFullYear(), now.getMonth(), 1)), today]
    case 'lastmonth': return [dateKey(new Date(now.getFullYear(), now.getMonth() - 1, 1)), dateKey(new Date(now.getFullYear(), now.getMonth(), 0))]
    default: return [daysAgo(29), today]
  }
}

export function formatMs(ms: number) {
  if (ms >= 1000) return `${(ms / 1000).toFixed(ms >= 10_000 ? 0 : 1)} s`
  return `${ms < 10 ? ms.toFixed(1) : Math.round(ms)} ms`
}

/** The 4xx and 5xx texts are the ones that Connector puts in error pages */
export const statusTexts: Record<string, string> = {
  100: 'Continue', 101: 'Switching Protocols',
  200: 'OK', 201: 'Created', 202: 'Accepted', 204: 'No Content', 206: 'Partial Content', 207: 'Multi-Status',
  301: 'Moved Permanently', 302: 'Found', 303: 'See Other', 304: 'Not Modified', 307: 'Temporary Redirect', 308: 'Permanent Redirect',
  400: 'Bad Request', 401: 'Unauthorized', 402: 'Payment Required', 403: 'Forbidden', 404: 'Not Found', 405: 'Method Not Allowed',
  406: 'Not Acceptable', 407: 'Proxy Authentication Required', 408: 'Request Timeout', 409: 'Conflict', 410: 'Gone', 411: 'Length Required',
  412: 'Precondition Failed', 413: 'Request Entity Too Large', 414: 'Request URI Too Long', 415: 'Unsupported Media Type',
  416: 'Requested Range Not Satisfiable', 417: 'Expectation Failed', 418: 'I\'m a teapot', 421: 'Misdirected Request',
  422: 'Unprocessable Entity', 423: 'Locked', 424: 'Failed Dependency', 425: 'Too Early', 426: 'Upgrade Required',
  428: 'Precondition Required', 429: 'Too Many Requests', 431: 'Request Header Fields Too Large', 444: 'No Response', 451: 'Unavailable For Legal Reasons',
  500: 'Internal Server Error', 501: 'Not Implemented', 502: 'Bad Gateway', 503: 'Service Unavailable', 504: 'Gateway Timeout',
  505: 'HTTP Version Not Supported', 506: 'Variant Also Negotiates', 507: 'Insufficient Storage', 508: 'Loop Detected', 510: 'Not Extended',
  511: 'Network Authentication Required', 520: 'Unknown Error', 521: 'Web Server Is Down', 522: 'Connection Timed Out',
  523: 'Origin Is Unreachable', 524: 'A Timeout Occurred', 525: 'SSL Handshake Failed', 526: 'Invalid SSL Certificate', 527: 'Railgun Error', 530: 'Site Is Frozen',
}
export function statusLabel(code: string | number) {
  return `${code} ${statusTexts[code] ?? ''}`.trim()
}
export function decodePath(path: string) {
  try {
    return decodeURIComponent(path)
  }
  catch {
    return path
  }
}
export function countryLabel(code: string) {
  return { '': 'Unknown', 'lan': 'LAN', 'loopback': 'Loopback' }[code.toLowerCase()] ?? countryName(code)
}

/** A ranked list from a few named counts */
export function toList(counts: Record<string, number>): RankedList {
  const Items = Object.entries(counts).map(([Key, Count]) => ({ Key, Count })).sort((a, b) => b.Count - a.Count)
  return { Items, Total: Items.reduce((sum, item) => sum + item.Count, 0), Distinct: Items.length }
}

/** Devices, browsers and systems, from the User-Agent headers */
export function clientLists(agents: RankedList) {
  const counts = { devices: {}, browsers: {}, systems: {}, versions: {} } as Record<'devices' | 'browsers' | 'systems' | 'versions', Record<string, number>>
  const add = (map: Record<string, number>, key: string, count: number) => map[key] = (map[key] ?? 0) + count
  let listed = 0
  for (const { Key, Count } of agents.Items ?? []) {
    const { device, browser, os, version } = parseUserAgent(Key)
    add(counts.devices, device, Count)
    add(counts.browsers, browser, Count)
    add(counts.systems, os, Count)
    add(counts.versions, `${os} ${version}`.trim(), Count)
    listed += Count
  }
  if (agents.Total > listed) for (const map of Object.values(counts)) add(map, 'Not listed', agents.Total - listed)
  return { devices: toList(counts.devices), browsers: toList(counts.browsers), systems: toList(counts.systems), versions: toList(counts.versions) }
}
