const pattern = /^(?:\d{1,3}\.){3}\d{1,3}$/

export function isIPv4(ip: string) {
  return pattern.test(ip) && ip.split('.').every(part => Number(part) <= 255)
}
export function ipToNumber(ip: string) {
  return ip.split('.').reduce((sum, part) => sum * 256 + Number(part), 0)
}
export function numberToIp(value: number) {
  return [24, 16, 8, 0].map(bits => Math.floor(value / 2 ** bits) % 256).join('.')
}
export function isPrivateIPv4(ip: string) {
  const [a, b] = ip.split('.').map(Number) as [number, number]
  return a === 10 || a === 127 || (a === 172 && b >= 16 && b <= 31) || (a === 192 && b === 168) || (a === 169 && b === 254)
}
/** Network address, and the first and last host of an address such as 192.168.1.20/24 */
export function subnet(cidr: string) {
  const [ip = '', bits = ''] = cidr.trim().split('/')
  const prefix = Number(bits)
  if (!isIPv4(ip) || !/^\d{1,2}$/.test(bits) || prefix > 32) return undefined
  const size = 2 ** (32 - prefix)
  const first = Math.floor(ipToNumber(ip) / size) * size
  const edge = prefix >= 31 ? 0 : 1
  return { cidr: `${numberToIp(first)}/${prefix}`, start: numberToIp(first + edge), end: numberToIp(first + size - 1 - edge), size }
}
/** http(s) links only, as some come from other servers */
export function webLink(url: string | undefined) {
  return url && /^https?:\/\//i.test(url) ? url : undefined
}
