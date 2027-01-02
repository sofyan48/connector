<script lang="ts">
// Kept while the details of an event are open
const filters = reactive({ type: '', severity: '', action: '' })
const search = ref('')
const page = ref(1)
</script>

<script setup lang="ts">
import type { EventAnalysis, EventSummary, SecurityEvent } from '@/lib/securityEvents'
import { BanIcon, SparklesIcon } from '@lucide/vue'
import { refDebounced, useStorage } from '@vueuse/core'
import { computed, reactive, ref, watch } from 'vue'
import type { BanRequest } from '@/components/security/BanDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import InkPanel from '@/components/common/InkPanel.vue'
import ListPager from '@/components/common/ListPager.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import AiAnalysisDialog from '@/components/security/AiAnalysisDialog.vue'
import BanDialog from '@/components/security/BanDialog.vue'
import RankedCard from '@/components/stats/RankedCard.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Spinner } from '@/components/ui/spinner'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useRefresh } from '@/composables/useRefresh'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { analyzeEvent } from '@/lib/eventAnalysis'
import { countryName, formatCount } from '@/lib/format'
import { actions, severities, severityVariant, types, verdicts } from '@/lib/securityEvents'

const searched = refDebounced(search, 300)
// Shared with the other lists, see usePagedList
const pageSize = useStorage('list_pageSize', 20)

const { data, error, reload } = useResource(async () => {
  const result = await api.get<{ Events: SecurityEvent[] | null, Total: number, Page: number, Pages: number, Banned: Record<string, boolean>, BanProblems: Record<string, string>, Summary: EventSummary, BannedClients: number, AIEnabled: boolean, Analyses: Record<number, EventAnalysis>, Analyzing: Record<number, boolean> }>('/api/securityevents/list', { page: page.value, pageSize: pageSize.value, ...filters, search: searched.value })
  // The page may no longer exist, for example after the events were removed
  if (page.value > result.Pages) page.value = result.Pages
  return result
})
watch([filters, searched, pageSize], () => {
  if (page.value === 1) reload()
  else page.value = 1
})
watch(page, reload)
useRefresh(reload, 5000)

const summary = computed(() => data.value?.Summary)
const cards = computed(() => {
  const all = summary.value
  const count = (value?: number) => all ? formatCount(value ?? 0) : '-'
  return [
    { label: 'Last 24 hours', text: count(all?.Recent), note: all?.Events ? `of ${count(all.Events)} events since ${new Date(all.Since).toLocaleDateString()}` : 'No events yet' },
    { label: 'High severity', text: count(all?.Severities.high), note: `${count(all?.Severities.medium)} medium, ${count(all?.Severities.low)} low` },
    { label: 'Only reported', text: count(all?.Actions.preview), note: `Not stopped. ${count(all?.Actions.blocked)} blocked, ${count(all?.Actions.banned)} banned` },
    { label: 'Clients', text: count(all?.Clients.Distinct), note: `${count(data.value?.BannedClients)} banned now` },
  ]
})

const selected = ref<SecurityEvent>()
const pending = ref(new Set<number>())
/** Also of events that are no longer on this page */
const analyses = ref(new Map<number, EventAnalysis>())
const analysisOf = (id: number) => analyses.value.get(id) ?? data.value?.Analyses[id]
const isAnalyzing = (id: number) => pending.value.has(id) || !!data.value?.Analyzing[id]
async function analyze(id: number) {
  pending.value.add(id)
  const result = await analyzeEvent(id)
  if (result) analyses.value.set(id, result)
  pending.value.delete(id)
  reload()
}
/** Starts the analysis, or shows its result */
function openAnalysis(event: SecurityEvent) {
  selected.value = event
  if (data.value?.AIEnabled && !analysisOf(event.ID) && !isAnalyzing(event.ID)) analyze(event.ID)
}

const banning = ref<BanRequest>()
async function clear() {
  if (!await confirm({ title: 'Remove all security events?', description: 'This cannot be undone.', action: 'Remove all' })) return
  await run(() => api.post('/api/securityevents/clear'), 'Security events removed')
  analyses.value.clear()
  page.value = 1
  reload()
}
</script>

<template>
  <BanDialog v-model="banning" @banned="reload" />
  <AiAnalysisDialog v-model="selected" :enabled="!!data?.AIEnabled" :running="!!selected && isAnalyzing(selected.ID)" :analysis="selected && analysisOf(selected.ID)" @analyze="selected && analyze(selected.ID)" />
  <PageHeader title="Security Events" description="What WAF rules, exploit checks, scan protection, rate limits and threat detection detected. Repeated detections of a client are counted in one row.">
    <Button variant="outline" @click="reload">Refresh</Button>
    <Button variant="destructive-soft" :disabled="!data?.Total" @click="clear">Clear</Button>
  </PageHeader>
  <InkPanel aria-label="Summary of all events">
    <dl class="grid grid-cols-2 gap-x-7 gap-y-6 @4xl:grid-cols-4">
      <div v-for="card in cards" :key="card.label" class="flex min-w-0 flex-col gap-1 @4xl:not-first:border-l @4xl:not-first:pl-7">
        <dt class="text-muted-foreground">{{ card.label }}</dt>
        <dd class="text-[1.75rem] leading-tight font-semibold tracking-[-0.03em] tabular-nums @2xl:text-[2.5rem]">{{ card.text }}</dd>
        <dd class="text-muted-foreground text-[0.8125rem]">{{ card.note }}</dd>
      </div>
    </dl>
  </InkPanel>
  <div v-if="summary?.Events" class="grid gap-5 *:min-w-0 md:grid-cols-2 xl:grid-cols-3">
    <RankedCard title="Top detections" description="By number of requests" note="Requests of all kept events." :limit="5" :list="summary.Rules" />
    <RankedCard title="Top clients" description="By number of requests" note="Requests of all kept events." :limit="5" :list="summary.Clients" />
    <RankedCard title="Top hosts" description="By number of requests" note="Requests of all kept events." :limit="5" :list="summary.Hosts" :label="host => host || '(no host)'" />
  </div>
  <SectionCard :title="data ? `${data.Total.toLocaleString()} events` : 'Events'" description="Up to 2,000 events are kept. The details show the latest requests of an event, with cookies, passwords and tokens hidden.">
    <div class="flex flex-wrap gap-2.5">
      <SearchInput v-model="search" placeholder="IP, host, path or rule" />
      <NativeSelect v-model="filters.type" aria-label="Type">
        <NativeSelectOption value="">All types</NativeSelectOption>
        <NativeSelectOption v-for="(label, value) in types" :key="value" :value="value">{{ label }}</NativeSelectOption>
      </NativeSelect>
      <NativeSelect v-model="filters.severity" aria-label="Severity">
        <NativeSelectOption value="">All severities</NativeSelectOption>
        <NativeSelectOption v-for="(label, value) in severities" :key="value" :value="value">{{ label }}</NativeSelectOption>
      </NativeSelect>
      <NativeSelect v-model="filters.action" aria-label="Action">
        <NativeSelectOption value="">All actions</NativeSelectOption>
        <NativeSelectOption v-for="(label, value) in actions" :key="value" :value="value">{{ label }}</NativeSelectOption>
      </NativeSelect>
    </div>
    <DataTable :columns="['Last seen', 'Detection', 'Client', 'Last request', 'Count', '']" :rows="data && (data.Events ?? [])" :error="error" empty="No security event">
      <template #default="{ row }">
        <TableCell class="align-top" :title="`First seen: ${new Date(row.FirstSeen).toLocaleString()}`">{{ new Date(row.LastSeen).toLocaleString() }}</TableCell>
        <TableCell class="min-w-56 align-top whitespace-normal">
          <p class="mb-1.5 text-[0.9375rem] font-semibold">{{ row.Rule }}</p>
          <div class="flex flex-wrap items-center gap-1.5">
            <StatusBadge :variant="severityVariant(row.Severity)">{{ severities[row.Severity] ?? row.Severity }}</StatusBadge>
            <Badge variant="secondary">{{ types[row.Type] ?? row.Type }}</Badge>
            <Badge variant="secondary">{{ actions[row.Action] ?? row.Action }}</Badge>
            <Badge v-if="analysisOf(row.ID)" :variant="verdicts[analysisOf(row.ID)!.Verdict]?.variant ?? 'secondary'"><SparklesIcon data-icon="inline-start" /> AI: {{ verdicts[analysisOf(row.ID)!.Verdict]?.label ?? analysisOf(row.ID)!.Verdict }}</Badge>
          </div>
          <div class="text-muted-foreground mt-1.5 text-[0.8125rem] break-words">{{ row.Detail }}</div>
          <Button variant="outline" size="sm" class="mt-2" @click="openAnalysis(row)">
            <Spinner v-if="isAnalyzing(row.ID)" data-icon="inline-start" /><SparklesIcon v-else data-icon="inline-start" />
            {{ isAnalyzing(row.ID) ? 'Analyzing' : analysisOf(row.ID) ? 'Show analysis' : 'Analyze with AI' }}
          </Button>
        </TableCell>
        <TableCell class="align-top">
          <div class="font-mono font-medium">{{ row.IP }}</div>
          <div class="text-muted-foreground text-[0.8125rem]">{{ row.Country ? countryName(row.Country) : 'Unknown' }}</div>
          <Button variant="destructive-soft" size="sm" class="mt-2" :disabled="data?.Banned[row.IP] || !!data?.BanProblems[row.IP]" @click="banning = { ip: row.IP, reason: `${row.Rule} on ${row.Host}` }"><BanIcon data-icon="inline-start" />{{ data?.Banned[row.IP] ? 'Banned' : 'Ban IP' }}</Button>
        </TableCell>
        <TableCell class="min-w-64 align-top break-all whitespace-normal">
          <div class="font-mono text-[0.8125rem] font-medium">{{ row.Method }} {{ row.Path }}</div>
          <div class="text-[0.8125rem]">{{ row.Host }}</div>
          <div class="text-muted-foreground text-[0.8125rem]">{{ row.UserAgent || '(no User-Agent)' }}</div>
        </TableCell>
        <TableCell class="align-top text-lg font-semibold tabular-nums">{{ row.Count }}</TableCell>
        <TableCell class="align-top"><Button variant="info" size="sm" as-child><RouterLink :to="`/security-events/${row.ID}`">Details</RouterLink></Button></TableCell>
      </template>
    </DataTable>
    <ListPager v-model:page="page" v-model:size="pageSize" :total="data?.Total ?? 0" :pages="data?.Pages ?? 1" />
  </SectionCard>
</template>
