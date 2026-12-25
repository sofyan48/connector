<script setup lang="ts">
import { CircleCheckIcon, PlayIcon, SquareIcon, TriangleAlertIcon } from '@lucide/vue'
import { computed, onMounted, ref } from 'vue'
import { toast } from 'vue-sonner'
import NetworkCard from '@/components/dashboard/NetworkCard.vue'
import RankingList from '@/components/dashboard/RankingList.vue'
import TrafficFlow from '@/components/dashboard/TrafficFlow.vue'
import VisitorMap from '@/components/dashboard/VisitorMap.vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { useNetworkStream } from '@/composables/useNetworkStream'
import { usePolling } from '@/composables/usePolling'
import { api, errorMessage } from '@/lib/api'
import { countryName, formatBytes, formatCount, formatDuration, formatTrend } from '@/lib/format'

interface Overview {
  SystemUptime: number
  TotalRequestToday: number
  ErrorRequestToday: number
  UniqueVisitorsToday: number
  BandwidthRxToday: number
  BandwidthTxToday: number
  /** -1 when it cannot be measured */
  ActiveConnections: number
  ProxyHostCount: number
  UpstreamCount: number
  Yesterday: { TotalRequest: number, ErrorRequest: number, UniqueVisitors: number }
}
interface SystemUsage {
  CPUUsage: number
  UsedRAM: string
  TotalRAM: string
  RAMUsage: number
  DiskUsed: number
  DiskTotal: number
  DiskUsage: number
  HostOS: string
  HostArch: string
  HostName: string
  Ready: boolean
}
interface Summary {
  TotalRequest: number
  RequestURL: Record<string, number> | null
  RequestMethods: Record<string, number> | null
}
interface Certificate { Domain: string, RemainingDays: number }
interface UptimeRecord { Name: string, Online: boolean }

const status = usePolling<{ Running: boolean, Option: { Port: number } }>('/api/proxy/status', 10_000)
const overview = usePolling<Overview>('/api/stats/overview', 10_000)
const system = usePolling<SystemUsage>('/api/stats/system', 10_000)
const countries = usePolling<Record<string, number> | null>('/api/stats/countries', 60_000)
const summary = usePolling<Summary>('/api/stats/summary', 60_000)
const certificates = usePolling<Certificate[] | null>('/api/cert/list?date=true', 60_000)
const uptime = usePolling<Record<string, UptimeRecord[] | null> | null>('/api/utm/list', 60_000)
const samples = useNetworkStream()

const running = computed(() => status.data.value?.Running)

// Stopping the proxy would cut off this page if it is served through it
const loopback = ref(false)
onMounted(async () => {
  loopback.value = await api.get<boolean>('/api/proxy/requestIsProxied').catch(() => false)
})

const switching = ref(false)
async function setRunning(enable: boolean) {
  switching.value = true
  try {
    await api.post('/api/proxy/enable', { enable })
    toast.success(enable ? 'Proxy started' : 'Proxy stopped')
  }
  catch (e) {
    toast.error(errorMessage(e))
  }
  await Promise.all([status.refresh(), overview.refresh()])
  switching.value = false
}

function percentage(part: number, total: number) {
  return total > 0 ? (part / total) * 100 : 0
}

const stats = computed(() => {
  const data = overview.data.value
  if (!data) return []
  const { Yesterday: yesterday } = data
  const errorRate = percentage(data.ErrorRequestToday, data.TotalRequestToday)
  return [
    { label: 'Requests today', value: formatCount(data.TotalRequestToday), note: formatTrend(data.TotalRequestToday, yesterday.TotalRequest) },
    { label: 'Unique visitors today', value: formatCount(data.UniqueVisitorsToday), note: formatTrend(data.UniqueVisitorsToday, yesterday.UniqueVisitors) },
    { label: 'Error rate today', value: `${errorRate.toFixed(2)}%`, note: formatTrend(errorRate, percentage(yesterday.ErrorRequest, yesterday.TotalRequest)) },
    { label: 'Bandwidth today', value: formatBytes(data.BandwidthRxToday + data.BandwidthTxToday), note: `${formatBytes(data.BandwidthRxToday)} in, ${formatBytes(data.BandwidthTxToday)} out` },
    { label: 'Active connections', value: data.ActiveConnections >= 0 ? formatCount(data.ActiveConnections) : '-', note: 'Established on proxy ports' },
    { label: 'Proxy hosts', value: formatCount(data.ProxyHostCount), note: 'Configured proxy rules' },
    { label: 'Upstream servers', value: formatCount(data.UpstreamCount), note: 'Active origins' },
    { label: 'Uptime', value: formatDuration(data.SystemUptime), note: 'Since Connector started' },
  ]
})

function sorted(counts: Record<string, number> | null | undefined) {
  return Object.entries(counts ?? {}).sort((a, b) => b[1] - a[1])
}

/** The largest entries, followed by the sum of all others */
function ranking(entries: [string, number][], limit: number, label = (key: string) => key) {
  const total = entries.reduce((sum, [, count]) => sum + count, 0)
  const rows = entries.slice(0, limit).map(([key, count]) => ({ label: label(key), count }))
  const rest = entries.slice(limit).reduce((sum, [, count]) => sum + count, 0)
  if (rest > 0) rows.push({ label: 'Others', count: rest })
  return rows.map(({ label, count }) => ({
    label,
    value: `${formatCount(count)} (${percentage(count, total).toFixed(1)}%)`,
    share: percentage(count, total),
  }))
}

const countryEntries = computed(() => sorted(countries.data.value))
const topCountries = computed(() => ranking(countryEntries.value, 5, countryName))
const methods = computed(() => ranking(sorted(summary.data.value?.RequestMethods), 5))
const paths = computed(() => {
  const entries = sorted(summary.data.value?.RequestURL).slice(0, 8)
  const total = summary.data.value?.TotalRequest ?? 0
  return entries.map(([label, count]) => ({
    label,
    value: `${formatCount(count)} (${percentage(count, total).toFixed(1)}%)`,
    share: percentage(count, entries[0]![1]),
  }))
})

const resources = computed(() => {
  const data = system.data.value
  // Not ready until the first sample was taken
  if (!data?.Ready) return []
  const rows = [{ label: 'CPU', value: `${data.CPUUsage.toFixed(1)}%`, share: data.CPUUsage }]
  const ram = `${data.RAMUsage.toFixed(1)}%`
  const ramKnown = data.UsedRAM !== 'Unknown' && data.TotalRAM !== 'Unknown'
  rows.push({ label: 'Memory', value: ramKnown ? `${data.UsedRAM} / ${data.TotalRAM} (${ram})` : ram, share: data.RAMUsage })
  if (data.DiskTotal > 0) {
    rows.push({ label: 'Disk', value: `${formatBytes(data.DiskUsed)} / ${formatBytes(data.DiskTotal)} (${data.DiskUsage.toFixed(1)}%)`, share: data.DiskUsage })
  }
  return rows
})
const hostInfo = computed(() => {
  const data = system.data.value
  return data ? [data.HostName, `${data.HostOS}/${data.HostArch}`].filter(Boolean).join(' · ') : 'Loading'
})

const certs = computed(() => {
  const list = certificates.data.value ?? []
  return {
    total: list.length,
    expiring: list.filter(cert => cert.RemainingDays > 0 && cert.RemainingDays <= 30),
    expired: list.filter(cert => cert.RemainingDays <= 0),
  }
})

const attention = computed(() => {
  const offline = Object.values(uptime.data.value ?? {})
    .map(records => records?.at(-1))
    .filter(record => record && !record.Online)
  return [
    ...offline.map(record => ({ tag: 'Offline', variant: 'destructive' as const, text: `${record!.Name} does not respond`, to: '/uptime' })),
    ...certs.value.expired.map(cert => ({ tag: 'Expired', variant: 'destructive' as const, text: `Certificate of ${cert.Domain} has expired`, to: '/certificates' })),
    ...certs.value.expiring.map(cert => ({ tag: 'Expiring', variant: 'warning' as const, text: `Certificate of ${cert.Domain} expires in ${cert.RemainingDays} day${cert.RemainingDays === 1 ? '' : 's'}`, to: '/certificates' })),
  ]
})
const attentionUnknown = computed(() => uptime.error.value || certificates.error.value)
</script>

<template>
  <div class="flex flex-wrap items-center gap-3">
    <h1 class="text-2xl font-semibold tracking-tight">
      Dashboard
    </h1>
    <Badge v-if="running" variant="success">
      Online on port {{ status.data.value?.Option.Port }}
    </Badge>
    <Badge v-else-if="running === false" variant="destructive">
      Offline
    </Badge>
    <div class="ml-auto">
      <Button v-if="running === false" :disabled="switching" @click="setRunning(true)">
        <Spinner v-if="switching" data-icon="inline-start" />
        <PlayIcon v-else data-icon="inline-start" />
        Start proxy
      </Button>
      <AlertDialog v-else-if="running && !loopback">
        <AlertDialogTrigger as-child>
          <Button variant="outline" :disabled="switching">
            <Spinner v-if="switching" data-icon="inline-start" />
            <SquareIcon v-else data-icon="inline-start" />
            Stop proxy
          </Button>
        </AlertDialogTrigger>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Stop the proxy?</AlertDialogTitle>
            <AlertDialogDescription>
              All proxied hosts become unreachable until you start it again. This panel keeps working.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction variant="destructive" @click="setRunning(false)">
              Stop proxy
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  </div>

  <Alert v-if="status.error.value" variant="destructive">
    <TriangleAlertIcon />
    <AlertTitle>The status could not be loaded</AlertTitle>
    <AlertDescription>{{ status.error.value }}. Trying again every few seconds.</AlertDescription>
  </Alert>
  <Alert v-if="loopback">
    <TriangleAlertIcon />
    <AlertTitle>This panel is served through the proxy</AlertTitle>
    <AlertDescription>To stop the proxy, first remove the proxy rule of this panel and open it by its IP address.</AlertDescription>
  </Alert>

  <section aria-label="Today" class="grid grid-cols-2 gap-4 lg:grid-cols-4">
    <template v-if="stats.length">
      <Card v-for="stat in stats" :key="stat.label" size="sm">
        <CardHeader>
          <CardDescription>{{ stat.label }}</CardDescription>
        </CardHeader>
        <CardContent class="flex flex-col gap-1">
          <p class="text-2xl font-semibold tabular-nums">
            {{ stat.value }}
          </p>
          <p class="text-muted-foreground text-xs">
            {{ stat.note }}
          </p>
        </CardContent>
      </Card>
    </template>
    <template v-else>
      <Skeleton v-for="n in 8" :key="n" class="h-28" />
    </template>
  </section>

  <div class="grid gap-4 lg:grid-cols-3">
    <div class="flex min-w-0 flex-col gap-4 lg:col-span-2 xl:flex-row *:min-w-0 *:flex-1">
      <NetworkCard title="Network in" field="RX" color="var(--chart-1)" :samples="samples" />
      <NetworkCard title="Network out" field="TX" color="var(--chart-2)" :samples="samples" />
    </div>
    <Card>
      <CardHeader>
        <CardTitle><h2>Needs attention</h2></CardTitle>
        <CardDescription>Upstream servers and certificates</CardDescription>
      </CardHeader>
      <CardContent class="flex max-h-60 flex-col gap-3 overflow-y-auto">
        <p v-if="attentionUnknown" class="text-destructive text-sm">
          Not everything could be checked: {{ attentionUnknown }}
        </p>
        <RouterLink v-for="item in attention" :key="item.tag + item.text" :to="item.to" class="flex items-start gap-2 text-sm hover:underline">
          <Badge :variant="item.variant">{{ item.tag }}</Badge>
          <span class="min-w-0 wrap-anywhere">{{ item.text }}</span>
        </RouterLink>
        <p v-if="!attention.length && !attentionUnknown" class="text-muted-foreground flex items-center gap-2 text-sm">
          <CircleCheckIcon class="text-success size-4" /> Nothing to report
        </p>
      </CardContent>
    </Card>
  </div>

  <TrafficFlow />

  <Card>
    <CardHeader>
      <CardTitle><h2>Visitor locations</h2></CardTitle>
      <CardDescription>
        Unique visitors today from {{ countryEntries.length }} {{ countryEntries.length === 1 ? 'origin' : 'origins' }}.
        <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer" class="hover:underline">IP Geolocation by DB-IP</a>
      </CardDescription>
    </CardHeader>
    <CardContent class="grid items-center gap-6 lg:grid-cols-3">
      <VisitorMap :visitors="countries.data.value ?? {}" class="lg:col-span-2" />
      <RankingList :rows="topCountries" />
    </CardContent>
    <CardFooter>
      <Button variant="outline" as-child>
        <RouterLink to="/statistics">View statistics</RouterLink>
      </Button>
    </CardFooter>
  </Card>

  <div class="grid gap-4 md:grid-cols-2">
    <Card>
      <CardHeader>
        <CardTitle><h2>Top requested paths</h2></CardTitle>
        <CardDescription>Most requested URLs today</CardDescription>
      </CardHeader>
      <CardContent>
        <RankingList :rows="paths" />
      </CardContent>
    </Card>
    <Card>
      <CardHeader>
        <CardTitle><h2>Request methods</h2></CardTitle>
        <CardDescription>HTTP methods of proxied requests today</CardDescription>
      </CardHeader>
      <CardContent>
        <RankingList :rows="methods" />
      </CardContent>
    </Card>
    <Card>
      <CardHeader>
        <CardTitle><h2>TLS certificates</h2></CardTitle>
        <CardDescription>Certificates in the local store</CardDescription>
      </CardHeader>
      <CardContent class="flex-1">
        <dl class="grid grid-cols-3 gap-4">
          <div>
            <dt class="text-muted-foreground text-sm">Total</dt>
            <dd class="text-2xl font-semibold tabular-nums">{{ certificates.data.value ? certs.total : '-' }}</dd>
          </div>
          <div>
            <dt class="text-muted-foreground text-sm">Expiring soon</dt>
            <dd class="text-2xl font-semibold tabular-nums">{{ certificates.data.value ? certs.expiring.length : '-' }}</dd>
          </div>
          <div>
            <dt class="text-muted-foreground text-sm">Expired</dt>
            <dd class="text-2xl font-semibold tabular-nums">{{ certificates.data.value ? certs.expired.length : '-' }}</dd>
          </div>
        </dl>
      </CardContent>
      <CardFooter>
        <Button variant="outline" as-child>
          <RouterLink to="/certificates">Manage certificates</RouterLink>
        </Button>
      </CardFooter>
    </Card>
    <Card>
      <CardHeader>
        <CardTitle><h2>System resources</h2></CardTitle>
        <CardDescription>{{ hostInfo }}</CardDescription>
      </CardHeader>
      <CardContent>
        <RankingList v-if="resources.length" :rows="resources" />
        <p v-else class="text-muted-foreground text-sm">Waiting for the first measurement</p>
      </CardContent>
    </Card>
  </div>
</template>
