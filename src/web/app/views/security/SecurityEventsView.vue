<script setup lang="ts">
import { refDebounced } from '@vueuse/core'
import { reactive, ref, watch } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import PageButtons from '@/components/common/PageButtons.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { countryName } from '@/lib/format'

interface SecurityEvent {
  FirstSeen: string
  LastSeen: string
  Type: string
  Severity: string
  Action: string
  Rule: string
  Detail: string
  IP: string
  Country: string
  Method: string
  Host: string
  Path: string
  UserAgent: string
  Count: number
}
const types: Record<string, string> = { waf: 'WAF rule', exploit: 'Exploit check', scan: 'Scan', ratelimit: 'Rate limit' }
const severities: Record<string, string> = { high: 'High', medium: 'Medium', low: 'Low' }
const actions: Record<string, string> = { blocked: 'Blocked', banned: 'Banned', preview: 'Preview only' }
const filters = reactive({ type: '', severity: '', action: '' })
const search = ref('')
const searched = refDebounced(search, 300)
const page = ref(1)

const { data, error, reload } = useResource(() => api.get<{ Events: SecurityEvent[] | null, Total: number, Page: number, Pages: number }>('/api/securityevents/list', { page: page.value, ...filters, search: searched.value }))
watch([filters, searched], () => {
  if (page.value === 1) reload()
  else page.value = 1
})
watch(page, reload)

async function ban(ip: string) {
  if (!await confirm({ title: `Ban ${ip}?`, description: 'The address is blocked on all hosts, for the duration set in Scan Protection.', action: 'Ban' })) return
  await run(() => api.post('/api/scanprotect/ban', { ip }), `${ip} banned`)
  reload()
}
async function clear() {
  if (!await confirm({ title: 'Remove all security events?', description: 'This cannot be undone.', action: 'Remove all' })) return
  await run(() => api.post('/api/securityevents/clear'), 'Security events removed')
  page.value = 1
  reload()
}
</script>

<template>
  <PageHeader title="Security Events" description="What WAF rules, exploit checks, scan protection and rate limits detected. Repeated detections of a client are counted in one row.">
    <Button variant="outline" @click="reload">Refresh</Button>
    <Button variant="outline" :disabled="!data?.Total" @click="clear">Clear</Button>
  </PageHeader>
  <SectionCard :title="data ? `${data.Total.toLocaleString()} events` : 'Events'" description="Up to 2,000 events are kept. Queries, request bodies and cookies are never recorded.">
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
    <DataTable :columns="['Last seen', 'Detection', 'Client', 'Last request', 'Count']" :rows="data && (data.Events ?? [])" :error="error" empty="No security event">
      <template #default="{ row }">
        <TableCell class="align-top" :title="`First seen: ${new Date(row.FirstSeen).toLocaleString()}`">{{ new Date(row.LastSeen).toLocaleString() }}</TableCell>
        <TableCell class="min-w-56 align-top whitespace-normal">
          <p class="mb-1.5 text-[0.9375rem] font-semibold">{{ row.Rule }}</p>
          <div class="flex flex-wrap items-center gap-1.5">
            <StatusBadge :variant="row.Severity === 'high' ? 'destructive' : row.Severity === 'medium' ? 'warning' : 'info'">{{ severities[row.Severity] ?? row.Severity }}</StatusBadge>
            <Badge variant="secondary">{{ types[row.Type] ?? row.Type }}</Badge>
            <Badge variant="secondary">{{ actions[row.Action] ?? row.Action }}</Badge>
          </div>
          <div class="text-muted-foreground mt-1.5 text-[0.8125rem] break-words">{{ row.Detail }}</div>
        </TableCell>
        <TableCell class="align-top">
          <div class="font-mono font-medium">{{ row.IP }}</div>
          <div class="text-muted-foreground text-[0.8125rem]">{{ row.Country ? countryName(row.Country) : 'Unknown' }}</div>
          <Button variant="outline" size="xs" class="mt-1.5" @click="ban(row.IP)">Ban</Button>
        </TableCell>
        <TableCell class="min-w-64 align-top break-all whitespace-normal">
          <div class="font-mono text-[0.8125rem] font-medium">{{ row.Method }} {{ row.Path }}</div>
          <div class="text-[0.8125rem]">{{ row.Host }}</div>
          <div class="text-muted-foreground text-[0.8125rem]">{{ row.UserAgent || '(no User-Agent)' }}</div>
        </TableCell>
        <TableCell class="align-top text-lg font-semibold tabular-nums">{{ row.Count }}</TableCell>
      </template>
    </DataTable>
    <PageButtons v-model="page" :pages="data?.Pages ?? 1" />
  </SectionCard>
</template>
