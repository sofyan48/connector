function scale(value: number, units: string[], digits: number) {
  let i = 0
  while (value >= 1000 && i < units.length - 1) {
    value /= 1000
    i++
  }
  return `${value.toFixed(i === 0 || value >= 100 ? 0 : digits)} ${units[i]}`
}

export function formatBytes(bytes: number) {
  return bytes >= 0 ? scale(bytes, ['B', 'KB', 'MB', 'GB', 'TB', 'PB'], 2) : '-'
}

export function formatBitrate(bps: number) {
  return scale(Math.max(bps, 0), ['bps', 'Kbps', 'Mbps', 'Gbps'], 2)
}

const compact = new Intl.NumberFormat('en', { notation: 'compact', maximumFractionDigits: 1 })

export function formatCount(value: number) {
  return value >= 10_000 ? compact.format(value) : value.toLocaleString('en')
}

export function formatDuration(seconds: number) {
  if (!(seconds >= 0)) return '-'
  const days = Math.floor(seconds / 86400)
  const hours = Math.floor((seconds % 86400) / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  if (days > 0) return `${days}d ${hours}h ${minutes}m`
  if (hours > 0) return `${hours}h ${minutes}m`
  return `${minutes}m`
}

/** Compare today with yesterday, such as "▲ 12.0% vs yesterday" */
export function formatTrend(today: number, yesterday: number) {
  if (yesterday <= 0) return 'No data from yesterday'
  const change = ((today - yesterday) / yesterday) * 100
  // Large percentages are hard to read, so show those as a multiple
  if (change > 300) {
    const ratio = today / yesterday
    return `▲ ${ratio < 10 ? ratio.toFixed(1) : Math.round(ratio)}x vs yesterday`
  }
  return `${change >= 0 ? '▲' : '▼'} ${Math.abs(change).toFixed(1)}% vs yesterday`
}

const countries = new Intl.DisplayNames('en', { type: 'region' })

/** Name of an ISO country code. Addresses without a country are LAN or reserved ones. */
export function countryName(code: string) {
  if (!/^[a-z]{2}$/i.test(code)) return 'LAN / Reserved'
  return countries.of(code.toUpperCase()) ?? code
}
