<script setup lang="ts">
import { CircleCheckIcon, FileWarningIcon, PlayIcon, PlusIcon, ServerOffIcon, SquareIcon } from '@lucide/vue'
import { computed, ref } from 'vue'
import { toast } from 'vue-sonner'
import IconTile from '@/components/common/IconTile.vue'
import InkPanel from '@/components/common/InkPanel.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import NetworkChart from '@/components/dashboard/NetworkChart.vue'
import RankingList from '@/components/dashboard/RankingList.vue'
import VisitorMap from '@/components/dashboard/VisitorMap.vue'
import TrendChart from '@/components/stats/TrendChart.vue'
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
import { Progress } from '@/components/ui/progress'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { useNetworkStream } from '@/composables/useNetworkStream'
import { usePolling } from '@/composables/usePolling'
import { useRefresh } from '@/composables/useRefresh'
import { errorMessage } from '@/lib/api'
import { countryName, formatBytes, formatCount, formatDuration, formatTrend } from '@/lib/format'
import type { TrendPoint } from '@/lib/stats'
import { formatMs } from '@/lib/stats'
import { useIngressStore } from '@/stores/ingress'
import { useUptimeStore } from '@/stores/uptime'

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

const ingress = useIngressStore()
const uptime = useUptimeStore()
useRefresh(ingress.loadStatus, 10_000)
useRefresh(uptime.load, 60_000)
const overview = usePolling<Overview>('/api/stats/overview', 10_000)
const system = usePolling<SystemUsage>('/api/stats/system', 10_000)
const countries = usePolling<Record<string, number> | null>('/api/stats/countries', 60_000)
const summary = usePolling<Summary>('/api/stats/summary', 60_000)
const trend = usePolling<TrendPoint[]>('/api/analytic/today', 60_000)
const certificates = usePolling<Certificate[] | null>('/api/cert/list?date=true', 60_000)
const samples = useNetworkStream()

// Stopping the proxy would cut off this page if it is served through it
ingress.loadProxied()

const switching = ref(false)
async function setRunning(enable: boolean) {
  switching.value = true
  try {
    await ingress.setRunning(enable)
    toast.success(enable ? 'Proxy started' : 'Proxy stopped')
  }
  catch (e) {
    toast.error(errorMessage(e))
  }
  await overview.refresh()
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
    { label: 'Unique visitors today', value: formatCount(data.UniqueVisitorsToday), note: formatTrend(data.UniqueVisitorsToday, yesterday.UniqueVisitors) },
    { label: 'Error rate today', value: `${errorRate.toFixed(2)}%`, note: formatTrend(errorRate, percentage(yesterday.ErrorRequest, yesterday.TotalRequest)) },
    { label: 'Bandwidth today', value: formatBytes(data.BandwidthRxToday + data.BandwidthTxToday), note: `${formatBytes(data.BandwidthRxToday)} in, ${formatBytes(data.BandwidthTxToday)} out` },
    { label: 'Active connections', value: data.ActiveConnections >= 0 ? formatCount(data.ActiveConnections) : '-', note: 'on proxy ports' },
  ]
})

const hasResponseTimes = computed(() => trend.data.value?.some(point => point.AvgMs !== null))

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
const methodColors = ['var(--chart-1)', 'var(--chart-4)', 'var(--chart-2)', 'var(--chart-3)', 'var(--chart-5)', 'var(--map-land)']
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
  const offline = Object.values(uptime.records ?? {})
    .map(records => records?.at(-1))
    .filter(record => record && !record.Online)
  return [
    ...offline.map(record => ({ icon: ServerOffIcon, tone: 'destructive' as const, title: record!.Name, text: 'The upstream does not respond', to: '/uptime' })),
    ...certs.value.expired.map(cert => ({ icon: FileWarningIcon, tone: 'destructive' as const, title: cert.Domain, text: 'Certificate has expired', to: '/certificates' })),
    ...certs.value.expiring.map(cert => ({ icon: FileWarningIcon, tone: 'warning' as const, title: cert.Domain, text: `Certificate expires in ${cert.RemainingDays} day${cert.RemainingDays === 1 ? '' : 's'}`, to: '/certificates' })),
  ]
})
const attentionUnknown = computed(() => uptime.error || certificates.error.value)
</script>

<template>
  <PageHeader title="Dashboard">
    <template #badge>
      <StatusBadge v-if="ingress.running" variant="success">Online on port {{ ingress.port }}</StatusBadge>
      <StatusBadge v-else-if="ingress.running === false" variant="destructive">Offline</StatusBadge>
    </template>
    <Button v-if="ingress.running === false" variant="success" :disabled="switching" @click="setRunning(true)">
      <Spinner v-if="switching" data-icon="inline-start" />
      <PlayIcon v-else data-icon="inline-start" />
      Start proxy
    </Button>
    <AlertDialog v-else-if="ingress.running && !ingress.proxied">
      <AlertDialogTrigger as-child>
        <Button variant="warning" :disabled="switching">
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
    <Button as-child>
      <RouterLink to="/hosts/new"><PlusIcon data-icon="inline-start" /> Add host</RouterLink>
    </Button>
  </PageHeader>

  <Notice v-if="ingress.error" kind="error" title="The status could not be loaded">{{ ingress.error }}. Trying again every few seconds.</Notice>
  <Notice v-if="ingress.proxied" title="This panel is served through the proxy">To stop the proxy, first remove the proxy rule of this panel and open it by its IP address.</Notice>

  <InkPanel aria-label="Today">
    <div class="grid gap-x-10 gap-y-6 @4xl:grid-cols-[minmax(0,3fr)_minmax(15rem,1fr)]">
      <div class="flex min-w-0 flex-col gap-6">
        <div class="flex flex-col gap-1.5">
          <h2 class="text-muted-foreground">Requests today</h2>
          <p v-if="overview.data.value" class="flex flex-wrap items-baseline gap-x-4 gap-y-1">
            <span class="text-5xl font-semibold tracking-[-0.03em] tabular-nums">{{ formatCount(overview.data.value.TotalRequestToday) }}</span>
            <span class="text-muted-foreground">{{ formatTrend(overview.data.value.TotalRequestToday, overview.data.value.Yesterday.TotalRequest) }}</span>
          </p>
          <Skeleton v-else class="h-12 w-48" />
        </div>
        <NetworkChart :samples="samples" />
      </div>
      <dl class="grid content-end gap-x-8 @lg:grid-cols-2 @4xl:grid-cols-1">
        <div v-for="stat in stats" :key="stat.label" class="flex flex-col gap-1 border-t py-3.5">
          <dt class="text-muted-foreground text-[0.8125rem]">{{ stat.label }}</dt>
          <dd class="flex flex-wrap items-baseline gap-x-2.5">
            <span class="text-[1.625rem] leading-tight font-semibold tracking-[-0.03em] tabular-nums">{{ stat.value }}</span>
            <span class="text-muted-foreground text-[0.8125rem]">{{ stat.note }}</span>
          </dd>
        </div>
        <template v-if="!stats.length"><Skeleton v-for="n in 4" :key="n" class="mb-3 h-16" /></template>
      </dl>
    </div>
  </InkPanel>

  <div class="grid gap-5 *:min-w-0 xl:grid-cols-[minmax(0,2.4fr)_minmax(0,1fr)]">
    <SectionCard title="Response time" description="From forwarding a request until the upstream sends its headers, today by hour">
      <p v-if="trend.error.value" class="text-destructive text-sm">{{ trend.error.value }}</p>
      <TrendChart v-else-if="trend.data.value && hasResponseTimes" :points="trend.data.value" :label="point => point.Label" :format="formatMs" chart-class="h-72" :series="[{ key: 'AvgMs', label: 'Average', color: 'var(--chart-1)' }, { key: 'P95Ms', label: 'P95', color: 'var(--chart-3)' }]" />
      <p v-else-if="trend.data.value" class="text-muted-foreground text-sm">No upstream response time was recorded today</p>
      <Skeleton v-else class="h-80" />
    </SectionCard>
    <div class="grid gap-5 *:min-w-0 md:max-xl:grid-cols-2">
      <SectionCard title="Needs attention" description="Upstream servers and certificates">
        <p v-if="attentionUnknown" class="text-destructive text-sm">
          Not everything could be checked: {{ attentionUnknown }}
        </p>
        <ul v-if="attention.length" class="flex max-h-72 flex-col divide-y overflow-y-auto">
          <li v-for="item in attention" :key="item.title + item.text">
            <RouterLink :to="item.to" class="group flex items-center gap-3 py-3">
              <IconTile :icon="item.icon" :tone="item.tone" />
              <span class="flex min-w-0 flex-col">
                <span class="font-medium wrap-anywhere group-hover:underline">{{ item.title }}</span>
                <span class="text-muted-foreground text-[0.8125rem]">{{ item.text }}</span>
              </span>
            </RouterLink>
          </li>
        </ul>
        <p v-else-if="!attentionUnknown" class="flex items-center gap-3 font-medium">
          <IconTile :icon="CircleCheckIcon" tone="success" /> Nothing to report
        </p>
      </SectionCard>
      <SectionCard title="This server" :description="hostInfo">
        <template v-if="overview.data.value" #action><span class="text-muted-foreground text-[0.8125rem]">Up {{ formatDuration(overview.data.value.SystemUptime) }}</span></template>
        <ul v-if="resources.length" class="flex flex-col gap-4">
          <li v-for="row in resources" :key="row.label" class="flex flex-col gap-2">
            <span class="flex justify-between gap-4"><span>{{ row.label }}</span><span class="text-muted-foreground tabular-nums">{{ row.value }}</span></span>
            <Progress :model-value="Math.min(row.share, 100)" :aria-label="row.label" />
          </li>
        </ul>
        <p v-else class="text-muted-foreground text-sm">Waiting for the first measurement</p>
      </SectionCard>
    </div>
  </div>

  <SectionCard title="Visitor locations">
    <template #description>
      Unique visitors today from {{ countryEntries.length }} {{ countryEntries.length === 1 ? 'origin' : 'origins' }}.
      <a href="https://db-ip.com" target="_blank" rel="noopener noreferrer" class="hover:underline">IP Geolocation by DB-IP</a>
    </template>
    <template #action><Button variant="outline" size="sm" as-child><RouterLink to="/statistics">View statistics</RouterLink></Button></template>
    <div class="grid items-center gap-6 @3xl:grid-cols-[minmax(0,3fr)_minmax(15rem,1fr)]">
      <VisitorMap :visitors="countries.data.value ?? {}" />
      <RankingList :rows="topCountries" />
    </div>
  </SectionCard>

  <div class="grid gap-5 *:min-w-0 md:grid-cols-2 xl:grid-cols-3">
    <SectionCard title="Top requested paths" description="Most requested URLs today" class="md:max-xl:col-span-2">
      <RankingList :rows="paths" />
    </SectionCard>
    <SectionCard title="Request methods" description="HTTP methods of proxied requests today">
      <template v-if="methods.length">
        <div aria-hidden="true" class="flex h-11 gap-0.75 overflow-hidden rounded-lg">
          <span v-for="(row, index) in methods" :key="row.label" class="min-w-0.75 rounded-[3px]" :style="{ flexGrow: row.share, background: methodColors[index] }" />
        </div>
        <ul class="flex flex-col gap-2.5">
          <li v-for="(row, index) in methods" :key="row.label" class="flex items-center gap-2.5">
            <span aria-hidden="true" class="size-2.5 rounded-[3px]" :style="{ background: methodColors[index] }" />
            {{ row.label }} <span class="ml-auto font-medium tabular-nums">{{ row.value }}</span>
          </li>
        </ul>
      </template>
      <p v-else class="text-muted-foreground text-sm">No data recorded today</p>
    </SectionCard>
    <SectionCard title="TLS certificates" description="Certificates in the local store">
      <p class="text-[2.75rem] leading-none font-semibold tracking-[-0.03em] tabular-nums">{{ certificates.data.value ? certs.total : '-' }}</p>
      <dl class="flex flex-col gap-3 border-t pt-4">
        <div class="flex items-center justify-between"><dt>Expiring soon</dt><dd><Badge :variant="certs.expiring.length ? 'warning' : 'secondary'">{{ certificates.data.value ? certs.expiring.length : '-' }}</Badge></dd></div>
        <div class="flex items-center justify-between"><dt>Expired</dt><dd><Badge :variant="certs.expired.length ? 'destructive' : 'secondary'">{{ certificates.data.value ? certs.expired.length : '-' }}</Badge></dd></div>
      </dl>
      <template #footer><Button variant="outline" as-child><RouterLink to="/certificates">Manage certificates</RouterLink></Button></template>
    </SectionCard>
  </div>
</template>
