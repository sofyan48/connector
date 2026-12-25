export interface ClientInfo { device: string, browser: string, os: string, version: string }

const bots = 'Bots & Scripts'
const botPattern = /bot\b|crawl|spider|slurp|nuhk|CensysInspect|facebookexternalhit|Palo Alto|InternetMeasurement|Teoma|ia_archiver|Go-http-client|cpp-httplib|python|\bJava\/|zgrab|ALittle Client|curl|Wget|\/\//i

// The first match wins. Most browsers also name the ones they are compatible with.
const browsers: [RegExp, string][] = [
  [/OPR|Opera/, 'Opera'],
  [/Edge/, 'Microsoft Legacy Edge'],
  [/Edg/, 'Microsoft Edge'],
  [/MSIE|Trident\//, 'Internet Explorer'],
  [/Chrome|CriOS/, 'Chrome'],
  [/Firefox|FxiOS/, 'Firefox'],
  [/Safari/, 'Safari'],
]
const windows: Record<string, string> = { '10.0': '10', '6.3': '8.1', '6.2': '8', '6.1': '7', '6.0': 'Vista', '5.2': 'Server 2003', '5.1': 'XP', '5.0': '2000' }

function system(ua: string): [string, string] {
  const nt = /Windows NT ([\d.]+)/.exec(ua)
  if (nt) return ['Windows', windows[nt[1]!] ?? nt[1]!]
  if (/Windows/.test(ua)) return ['Windows', '']
  if (/Android/.test(ua)) return ['Android', /Android ([\d.]+)/.exec(ua)?.[1] ?? '']
  if (/OpenBSD/.test(ua)) return ['OpenBSD', '']
  if (/CrOS/.test(ua)) return ['Chrome OS', '']
  if (/iPhone|iPad|iPod/.test(ua)) return ['iOS', /OS ([\d_]+)/.exec(ua)?.[1]?.replaceAll('_', '.') ?? '']
  if (/Mac OS|Macintosh/.test(ua)) return ['macOS', /Mac OS X ([\d._]+)/.exec(ua)?.[1]?.replaceAll('_', '.') ?? '']
  if (/Linux|X11/.test(ua)) return ['Linux', '']
  return ['Unknown', '']
}

/** Device, browser and operating system of a User-Agent header */
export function parseUserAgent(ua: string): ClientInfo {
  const [os, version] = system(ua)
  if (!ua || botPattern.test(ua)) return { device: bots, browser: bots, os: bots, version: '' }
  const browser = browsers.find(([pattern]) => pattern.test(ua))?.[1]
  // Not a browser and not on a known system, such as "MyApp/1.0"
  if (!browser && os === 'Unknown') return { device: bots, browser: bots, os: bots, version: '' }
  const tablet = /iPad|Tablet|PlayBook|Silk|Kindle/i.test(ua) || (/Android/i.test(ua) && !/Mobile/i.test(ua))
  const mobile = /Mobile|mini|Fennec|Android|iPhone|iPod/.test(ua)
  return { device: tablet ? 'Tablet' : mobile ? 'Mobile' : 'Desktop', browser: browser ?? 'Other', os, version }
}
