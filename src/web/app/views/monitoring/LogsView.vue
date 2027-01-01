<script setup lang="ts">
import { ArrowDownToLineIcon, DownloadIcon, ExternalLinkIcon, MaximizeIcon, RefreshCwIcon } from '@lucide/vue'
import { useFullscreen, useIntervalFn } from '@vueuse/core'
import { computed, ref, useTemplateRef, watch } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import RankedCard from '@/components/stats/RankedCard.vue'
import TrendChart from '@/components/stats/TrendChart.vue'
import { Badge } from '@/components/ui/badge'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { TableCell } from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useResource } from '@/composables/useResource'
import { run, saveFile } from '@/lib/action'
import { api, withQuery } from '@/lib/api'
import { formatBytes, formatCount } from '@/lib/format'
import { parseDate, statusLabel, toList } from '@/lib/stats'

interface LogFile { Title: string, Filename: string, Filesize: number }
interface LogSummary {
  total_requests: number
  total_valid: number
  total_errors: number
  request_methods: Record<string, number> | null
  hit_per_day: Record<string, number> | null
  hit_per_site: Record<string, number[]> | null
  unique_ips: Record<string, number> | null
  top_user_agents: Record<string, number> | null
  top_paths: Record<string, number> | null
}

const file = ref('')
const filter = ref('all')
const lines = ref('100')
const tab = ref('log')
const { data: files, error: filesError } = useResource(async () => {
  const groups = await api.get<Record<string, LogFile[] | null>>('/api/log/list')
  const list = Object.values(groups).flatMap(group => [...group ?? []].reverse())
  file.value ||= list[0]?.Filename ?? ''
  return list
})

// Connector escapes the log for use in HTML, but it is shown as text here
const entities: Record<string, string> = { '&lt;': '<', '&gt;': '>', '&amp;': '&', '&#34;': '"', '&#39;': '\'' }
const unescape = (text: string) => text.replace(/&(?:lt|gt|amp|#34|#39);/g, entity => entities[entity]!)

const box = useTemplateRef('box')
const viewer = useTemplateRef('viewer')
const { toggle: toggleFullscreen, isSupported: canFullscreen } = useFullscreen(viewer)
function scrollToEnd() {
  if (box.value) box.value.scrollTop = box.value.scrollHeight
}
const { data: log, error: logError, loading, reload: reloadLog } = useResource(async () => {
  if (!file.value) return ''
  return unescape(await api.text('/api/log/read', { file: file.value, filter: filter.value, lines: lines.value }))
})
watch(log, scrollToEnd, { flush: 'post' })
watch([file, filter, lines], reloadLog)
/** Lines with the status code of requests on its own. A whole file can be too large for that. */
const logLines = computed(() => {
  if (!log.value || lines.value === 'all') return undefined
  return log.value.trimEnd().split('\n').map((line) => {
    const [, text, status] = /^(.*\s)([1-5]\d\d)\s*$/.exec(line) ?? []
    if (!status) return { text: line }
    return { text, status, color: { 4: 'text-warning', 5: 'text-destructive' }[status[0]!] ?? 'text-success' }
  })
})
const autoRefresh = ref(false)
useIntervalFn(() => {
  if (autoRefresh.value && tab.value === 'log' && !loading.value) reloadLog()
}, 3000)
const download = () => run(async () => saveFile(file.value, unescape(await api.text('/api/log/read', { file: file.value, filter: filter.value, lines: 'all' }))))
function openInTab() {
  window.open(withQuery('/api/log/read', { file: file.value, filter: filter.value, lines: lines.value }), '_blank', 'noopener')
}

// Reading the whole file for the summary can take a while, so only do it when it is shown
const { data: summary, error: summaryError, reload: reloadSummary } = useResource(async () => {
  if (!file.value || tab.value !== 'summary') return undefined
  const [totals, errors] = await Promise.all([
    api.get<LogSummary>('/api/log/summary', { file: file.value }, 120_000),
    api.get<string[][] | null>('/api/log/errors', { file: file.value }, 120_000),
  ])
  return { ...totals, errors: (errors ?? []).reverse().slice(0, 500) }
})
watch([file, tab], reloadSummary)
const named = (counts: Record<string, number> | null | undefined) => toList(Object.fromEntries(Object.entries(counts ?? {}).map(([key, count]) => [unescape(key), count])))
const days = computed(() => {
  const hits = Object.fromEntries(Object.entries(summary.value?.hit_per_day ?? {}).map(([day, count]) => [day.replaceAll('/', '-'), count]))
  const keys = Object.keys(hits).sort()
  if (!keys.length) return []
  const points: { Label: string, day: number, hits: number }[] = []
  const end = parseDate(keys.at(-1)!)
  for (const date = parseDate(keys[0]!); date <= end; date.setDate(date.getDate() + 1)) {
    const key = `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
    points.push({ Label: key, day: date.getDate(), hits: hits[key] ?? 0 })
  }
  return points
})
const sites = computed(() => Object.entries(summary.value?.hit_per_site ?? {}).map(([site, counts]) => ({
  site,
  total: counts.reduce((sum, count) => sum + count, 0),
  points: days.value.map(({ Label, day }) => ({ Label, hits: counts[day - 1] ?? 0 })),
})).sort((a, b) => b.total - a.total))
const dayLabel = (point: { Label: string }) => parseDate(point.Label).toLocaleDateString('en', { month: 'short', day: 'numeric' })
</script>

<template>
  <PageHeader title="Logs" description="Requests and system messages. Some files are large, so check the size before loading all lines." />
  <Notice v-if="filesError" kind="error">{{ filesError }}</Notice>
  <Tabs v-model="tab">
    <div class="flex flex-wrap items-center gap-2.5">
      <TabsList><TabsTrigger value="log">Log</TabsTrigger><TabsTrigger value="summary">Summary</TabsTrigger></TabsList>
      <NativeSelect v-model="file" aria-label="Log file" class="min-w-0">
        <NativeSelectOption v-if="!files?.length" value="">No log file</NativeSelectOption>
        <NativeSelectOption v-for="item in files" :key="item.Filename" :value="item.Filename">{{ item.Title }} ({{ formatBytes(item.Filesize) }})</NativeSelectOption>
      </NativeSelect>
      <template v-if="tab === 'log'">
        <NativeSelect v-model="filter" aria-label="Filter">
          <NativeSelectOption value="all">All messages</NativeSelectOption>
          <NativeSelectOption value="system">System</NativeSelectOption>
          <NativeSelectOption value="request">Requests</NativeSelectOption>
          <NativeSelectOption value="error">Errors</NativeSelectOption>
        </NativeSelect>
        <NativeSelect v-model="lines" aria-label="Lines">
          <NativeSelectOption v-for="count in ['100', '300', '500', '1000', '2000']" :key="count" :value="count">Last {{ count }} lines</NativeSelectOption>
          <NativeSelectOption value="all">All lines</NativeSelectOption>
        </NativeSelect>
        <div class="flex items-center gap-2 sm:ml-auto">
          <Switch id="auto" v-model="autoRefresh" /><Label for="auto">Refresh every 3 s</Label>
        </div>
      </template>
    </div>
    <TabsContent value="log">
      <Notice v-if="logError" kind="error">{{ logError }}</Notice>
      <div ref="viewer" class="ink flex h-[70svh] min-h-80 flex-col rounded-3xl">
        <div class="flex items-center gap-1.5 border-b px-3 py-2 sm:pl-6">
          <span class="text-muted-foreground mr-auto min-w-0 truncate font-mono text-[0.8125rem]">{{ file }}</span>
          <IconButton :icon="RefreshCwIcon" label="Refresh" @click="reloadLog" />
          <IconButton :icon="ArrowDownToLineIcon" label="Scroll to the end" @click="scrollToEnd" />
          <IconButton :icon="DownloadIcon" label="Download the whole file" :disabled="!file" @click="download" />
          <IconButton :icon="ExternalLinkIcon" label="Open in a new tab" :disabled="!file" @click="openInTab" />
          <IconButton v-if="canFullscreen" :icon="MaximizeIcon" label="Full screen" @click="toggleFullscreen" />
        </div>
        <pre ref="box" tabindex="0" aria-label="Log" class="min-h-0 flex-1 overflow-auto rounded-b-3xl px-4 py-4 font-mono text-[0.8125rem]/6 sm:px-6"><template v-if="logLines"><template v-for="(line, index) in logLines" :key="index">{{ line.text }}<span v-if="line.status" class="font-semibold" :class="line.color">{{ line.status }}</span>{{ '\n' }}</template></template><template v-else>{{ log || 'No matching message' }}</template></pre>
      </div>
    </TabsContent>
    <TabsContent value="summary" class="flex flex-col gap-5">
      <Notice v-if="summaryError" kind="error">{{ summaryError }}</Notice>
      <p v-else-if="!summary" class="text-muted-foreground text-sm">Reading the log file...</p>
      <template v-else>
        <SectionCard title="Requests">
          <dl class="flex flex-wrap gap-x-10 gap-y-4">
            <div v-for="[label, value] in [['Total', summary.total_requests], ['Successful', summary.total_valid], ['Errors', summary.total_errors]] as const" :key="label">
              <dt class="text-muted-foreground text-sm">{{ label }}</dt><dd class="text-2xl font-semibold tracking-tight tabular-nums">{{ formatCount(value) }}</dd>
            </div>
          </dl>
          <TrendChart v-if="days.length" :points="days" :label="dayLabel" :format="formatCount" :series="[{ key: 'hits', label: 'Requests per day', color: 'var(--chart-1)' }]" />
        </SectionCard>
        <SectionCard title="Errors" description="The newest 500 requests that were answered with 4xx or 5xx">
          <div class="max-h-96 overflow-y-auto">
            <DataTable :columns="['Time', 'Request', 'Status']" :rows="summary.errors" empty="No error">
              <template #default="{ row: [time = '', method = '', path = '', code = ''] }">
                <TableCell>{{ time }}</TableCell>
                <TableCell class="break-all whitespace-normal">{{ method }} {{ unescape(path) }}</TableCell>
                <TableCell><Badge :variant="code.startsWith('5') ? 'destructive' : 'warning'">{{ statusLabel(code) }}</Badge></TableCell>
              </template>
            </DataTable>
          </div>
        </SectionCard>
        <div class="grid gap-5 *:min-w-0 md:grid-cols-2">
          <RankedCard title="Methods" :list="named(summary.request_methods)" />
          <RankedCard title="IP addresses" :list="named(summary.unique_ips)" />
          <RankedCard title="Paths" :list="named(summary.top_paths)" />
          <RankedCard title="User agents" :list="named(summary.top_user_agents)" />
        </div>
        <SectionCard v-for="{ site, points } in sites" :key="site" :title="unescape(site)">
          <TrendChart :points="points" :label="dayLabel" :format="formatCount" :series="[{ key: 'hits', label: 'Requests per day', color: 'var(--chart-1)' }]" />
        </SectionCard>
      </template>
    </TabsContent>
  </Tabs>
</template>
