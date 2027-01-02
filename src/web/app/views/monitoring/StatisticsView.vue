<script setup lang="ts">
import { DownloadIcon, RefreshCwIcon } from '@lucide/vue'
import { useStorage } from '@vueuse/core'
import { computed, reactive, ref, shallowRef, watch } from 'vue'
import IconButton from '@/components/common/IconButton.vue'
import InkPanel from '@/components/common/InkPanel.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import RankedCard from '@/components/stats/RankedCard.vue'
import RankedDialog from '@/components/stats/RankedDialog.vue'
import TrendChart from '@/components/stats/TrendChart.vue'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api, withQuery } from '@/lib/api'
import { formatCount } from '@/lib/format'
import type { Dashboard, TrendPoint } from '@/lib/stats'
import { blockedSources, clientLists, countryLabel, dateKey, daysBetween, decodePath, formatMs, maxRangeDays, parseDate, rangeDates, ranges, statusLabel, toList } from '@/lib/stats'

const range = useStorage('connector_stats_range', '30d')
const customRange = useStorage('connector_stats_custom', '')
const dates = computed(() => {
  const [start, end] = customRange.value.split(',')
  return range.value === 'custom' && start && end ? [start, end] as const : rangeDates(range.value)
})
const { data, error, loading, reload } = useResource(() => api.get<Dashboard>('/api/analytic/dashboard', { start: dates.value[0], end: dates.value[1] }, 60_000))
watch(dates, reload)

const customOpen = ref(false)
const custom = reactive({ start: '', end: '' })
const today = dateKey(new Date())
function selectRange(value: unknown) {
  if (value !== 'custom') return void (range.value = String(value))
  Object.assign(custom, { start: dates.value[0], end: dates.value[1] })
  customOpen.value = true
}
async function applyCustom() {
  return run(async () => {
    const [start, end] = [custom.start, custom.end].sort()
    if (daysBetween(start!, end!) > maxRangeDays) throw new Error(`Select at most ${maxRangeDays} days`)
    customRange.value = `${start},${end}`
    range.value = 'custom'
  })
}

function exportAs(format: string) {
  window.open(withQuery('/api/analytic/exportRange', { start: dates.value[0], end: dates.value[1], format }), '_blank', 'noopener')
}
async function reset() {
  const [start, end] = dates.value
  if (!await confirm({ title: 'Reset these statistics?', description: `All statistics from ${start} to ${end} are deleted. This cannot be undone.`, action: 'Reset statistics' })) return
  if (await run(() => api.delete('/api/analytic/resetRange', { start, end }), 'Statistics deleted')) reload()
}

const day = (key: string) => parseDate(key).toLocaleDateString('en', { month: 'short', day: 'numeric' })
const pointLabel = (point: TrendPoint) => data.value?.Granularity === 'hour' ? point.Label : day(point.Label)

function change(current: number, previous: number) {
  const period = data.value!.Days > 1 ? `previous ${data.value!.Days} days` : range.value === 'today' ? 'yesterday' : 'previous day'
  if (!previous) return `No data for ${period}`
  const percent = (current - previous) / previous * 100
  return `${percent >= 0 ? '▲' : '▼'} ${Math.abs(percent).toFixed(1)}% vs ${period}`
}
const cards = computed(() => {
  if (!data.value) return []
  const { Current: now, Previous: before } = data.value
  const answered = now.Success + now.Redirect + now.Blocked + now.Error
  return [
    { label: 'Total requests', value: now.TotalRequest, text: formatCount(now.TotalRequest), note: change(now.TotalRequest, before.TotalRequest) },
    { label: 'Unique visitors', value: now.UniqueVisitors, text: formatCount(now.UniqueVisitors), note: change(now.UniqueVisitors, before.UniqueVisitors) },
    { label: 'Blocked requests', value: now.Blocked, text: formatCount(now.Blocked), note: change(now.Blocked, before.Blocked) },
    { label: 'Success rate', text: `${(answered ? (now.Success + now.Redirect) / answered * 100 : 0).toFixed(1)}%`, note: 'Successful requests and redirects' },
  ]
})
const status = computed(() => {
  const { Success, Redirect, Blocked, Error } = data.value!.Current
  return toList({ Success, Redirect, Blocked, Error })
})
const blocked = computed(() => blockedSources
  .map(source => ({ ...source, count: data.value!.BlockedBy[source.key] ?? 0 }))
  .filter(({ always, count }) => always || count > 0))
const sources = computed(() => {
  const { Direct, Search, Referral, Internal } = data.value!.TrafficSources
  return toList({ 'Direct': Direct, 'Search engines': Search, 'Other sites': Referral, 'Your own hosts': Internal })
})
const visitors = computed(() => toList({ ...data.value!.Users }))
const versions = computed(() => toList({ ...data.value!.IPVersions }))
const clients = computed(() => clientLists(data.value!.UserAgents))
const latency = computed(() => {
  const { AvgMs, P50Ms, P95Ms, P99Ms } = data.value!.Latency
  return [['Average', AvgMs], ['P50', P50Ms], ['P95', P95Ms], ['P99', P99Ms]] as const
})
const ruleName = (key: string) => key === '/' ? 'Default site' : key
const referrerName = (key: string) => key || 'Direct or none'

// The dashboard only has the paths of endpoints, their domains are loaded on demand
interface EndpointList { Items: { Host: string, Path: string, Count: number }[] | null, Total: number, Distinct: number, MissingDays: number }
const endpointsOpen = ref(false)
const endpoints = shallowRef<{ list?: { Items: { Key: string, Host: string, Count: number }[], Total: number, Distinct: number }, note?: string, error?: string }>({})
async function openEndpoints() {
  endpoints.value = {}
  endpointsOpen.value = true
  try {
    const result = await api.get<EndpointList>('/api/analytic/endpoints', { start: dates.value[0], end: dates.value[1] }, 60_000)
    endpoints.value = {
      list: { ...result, Items: (result.Items ?? []).map(({ Path, Host, Count }) => ({ Key: Path, Host, Count })) },
      note: result.MissingDays ? `${result.MissingDays} day${result.MissingDays === 1 ? ' was' : 's were'} recorded before Connector tracked the domain of endpoints and are not included.` : undefined,
    }
  }
  catch (e) {
    endpoints.value = { error: e instanceof Error ? e.message : String(e) }
  }
}
const tabs = ['Overview', 'Clients', 'Visitors', 'Upstreams']
</script>

<template>
  <PageHeader title="Statistics" :description="data ? `${data.Start} to ${data.End}, compared with ${data.PrevStart} to ${data.PrevEnd}` : 'Usage and traffic of your hosts'">
    <NativeSelect :model-value="range" aria-label="Period" @update:model-value="selectRange">
      <NativeSelectOption v-for="item in ranges" :key="item.value" :value="item.value">{{ item.label }}</NativeSelectOption>
    </NativeSelect>
    <Button v-if="range === 'custom'" variant="outline" @click="selectRange('custom')">Change dates</Button>
    <IconButton :icon="RefreshCwIcon" label="Refresh" :pending="loading" @click="reload" />
    <DropdownMenu>
      <DropdownMenuTrigger as-child><Button variant="outline"><DownloadIcon data-icon="inline-start" /> Export</Button></DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        <DropdownMenuItem @select="exportAs('csv')">Export as CSV</DropdownMenuItem>
        <DropdownMenuItem @select="exportAs('json')">Export as JSON</DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem variant="destructive" @select="reset">Reset statistics of this period</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  </PageHeader>

  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Skeleton v-else-if="!data" class="h-96" />
  <Notice v-else-if="!data.Current.TotalRequest" title="No requests in this period">Select a longer period, or check that traffic goes through Connector.</Notice>
  <template v-else>
    <InkPanel aria-label="Totals">
      <dl class="grid gap-x-7 gap-y-6 @md:grid-cols-2 @4xl:grid-cols-4">
        <div v-for="card in cards" :key="card.label" class="flex flex-col gap-1 @4xl:not-first:border-l @4xl:not-first:pl-7">
          <dt class="text-muted-foreground">{{ card.label }}</dt>
          <dd class="text-[2.5rem] leading-tight font-semibold tracking-[-0.03em] tabular-nums" :title="card.value?.toLocaleString('en')">{{ card.text }}</dd>
          <dd class="text-muted-foreground text-[0.8125rem]">{{ card.note }}</dd>
        </div>
      </dl>
    </InkPanel>
    <div class="grid gap-5 *:min-w-0 xl:grid-cols-2">
      <SectionCard title="Requests" description="Blocked requests were rejected by Connector and did not reach an upstream">
        <TrendChart :points="data.Trend ?? []" :label="pointLabel" :format="formatCount" :series="[{ key: 'Total', label: 'Total', color: 'var(--chart-1)' }, { key: 'Blocked', label: 'Blocked', color: 'var(--chart-2)' }]" />
        <div class="flex flex-col gap-3 border-t pt-4">
          <div class="flex flex-wrap items-baseline justify-between gap-x-4">
            <h3 class="text-sm font-medium">Blocked by</h3>
            <RouterLink to="/security-events" class="text-muted-foreground text-sm hover:underline">View security events</RouterLink>
          </div>
          <dl class="grid grid-cols-2 gap-x-5 gap-y-3 @md:grid-cols-3">
            <div v-for="source in blocked" :key="source.key"><dt class="text-muted-foreground text-sm">{{ source.label }}</dt><dd class="text-xl font-semibold tracking-tight tabular-nums">{{ formatCount(source.count) }}</dd></div>
          </dl>
        </div>
      </SectionCard>
      <SectionCard title="Response time" description="From forwarding a request until the upstream sends its headers">
        <template v-if="data.Latency.Count">
          <TrendChart :points="data.Trend ?? []" :label="pointLabel" :format="formatMs" :series="[{ key: 'AvgMs', label: 'Average', color: 'var(--chart-1)' }, { key: 'P95Ms', label: 'P95', color: 'var(--chart-3)' }]" />
          <div class="flex flex-col gap-3 border-t pt-4">
            <h3 class="text-sm font-medium">Average and percentiles</h3>
            <dl class="grid grid-cols-2 gap-x-5 gap-y-3 @md:grid-cols-4">
              <div v-for="[name, value] in latency" :key="name"><dt class="text-muted-foreground text-sm">{{ name }}</dt><dd class="text-xl font-semibold tracking-tight tabular-nums">{{ formatMs(value) }}</dd></div>
            </dl>
          </div>
        </template>
        <p v-else class="text-muted-foreground text-sm">No upstream response time was recorded in this period</p>
      </SectionCard>
    </div>

    <Tabs default-value="Overview">
      <TabsList><TabsTrigger v-for="tab in tabs" :key="tab" :value="tab">{{ tab }}</TabsTrigger></TabsList>
      <TabsContent value="Overview" class="grid gap-5 *:min-w-0 md:grid-cols-2 xl:grid-cols-3">
        <RankedCard title="Hosts" description="Proxy rules" :list="data.Applications" :label="ruleName" />
        <RankedCard title="Domains" :list="data.Domains" />
        <RankedCard title="Endpoints" :list="data.Endpoints" :label="decodePath" custom @all="openEndpoints" />
        <RankedCard title="Results" description="Errors are 4xx and 5xx answers and failed upstreams" :list="status" />
        <RankedCard title="Status codes" :list="data.StatusCodes" :label="statusLabel" />
        <RankedCard title="Methods" :list="data.Methods" />
        <RankedCard title="File types" :list="data.FileTypes" />
      </TabsContent>
      <TabsContent value="Clients" class="grid gap-5 *:min-w-0 md:grid-cols-2">
        <RankedCard title="Devices" :list="clients.devices" />
        <RankedCard title="Browsers" :list="clients.browsers" />
        <RankedCard title="Operating systems" :list="clients.systems" />
        <RankedCard title="System versions" :list="clients.versions" />
      </TabsContent>
      <TabsContent value="Visitors" class="grid gap-5 *:min-w-0 md:grid-cols-2 xl:grid-cols-3">
        <RankedCard title="Countries" description="Estimated by DB-IP, may not be accurate" :list="data.Countries" :label="countryLabel" />
        <RankedCard title="Client addresses" :list="data.ClientIPs" />
        <RankedCard title="Sources" description="By the Referer header" :list="sources" />
        <RankedCard title="Referring sites" :list="data.Referrers" :label="referrerName" />
        <RankedCard title="Visitors" description="Returning visitors were seen on 2 or more days, including the previous period" :list="visitors" />
        <RankedCard title="IP versions" description="Unique client addresses" :list="versions" />
      </TabsContent>
      <TabsContent value="Upstreams" class="grid gap-5 *:min-w-0 md:grid-cols-2">
        <RankedCard title="Upstreams" :list="data.Upstreams" :limit="10" />
        <RankedCard title="Forward types" :list="data.ForwardTypes" :limit="10" />
      </TabsContent>
    </Tabs>
  </template>

  <RankedDialog v-model:open="endpointsOpen" title="Endpoints" :list="endpoints.list" :error="endpoints.error" :note="endpoints.note" :label="decodePath" />
  <FormDialog v-model:open="customOpen" title="Custom range" action="Apply" :submit="applyCustom">
    <TextField v-model="custom.start" type="date" label="First day" required :max="today" />
    <TextField v-model="custom.end" type="date" label="Last day" required :max="today" />
  </FormDialog>
</template>
