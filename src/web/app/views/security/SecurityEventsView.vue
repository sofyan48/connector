<script lang="ts">
// Kept while the details of an event are open
const filters = reactive({ type: '', severity: '', action: '' })
const search = ref('')
const page = ref(1)
</script>

<script setup lang="ts">
import type { SecurityEvent } from '@/lib/securityEvents'
import { BanIcon } from '@lucide/vue'
import { refDebounced } from '@vueuse/core'
import { reactive, ref, watch } from 'vue'
import type { BanRequest } from '@/components/security/BanDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import PageButtons from '@/components/common/PageButtons.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import BanDialog from '@/components/security/BanDialog.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useRefresh } from '@/composables/useRefresh'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { countryName } from '@/lib/format'
import { actions, severities, severityVariant, types } from '@/lib/securityEvents'

const searched = refDebounced(search, 300)

const { data, error, reload } = useResource(() => api.get<{ Events: SecurityEvent[] | null, Total: number, Page: number, Pages: number, Banned: Record<string, boolean>, BanProblems: Record<string, string> }>('/api/securityevents/list', { page: page.value, ...filters, search: searched.value }))
watch([filters, searched], () => {
  if (page.value === 1) reload()
  else page.value = 1
})
watch(page, reload)
useRefresh(reload, 5000)

const banning = ref<BanRequest>()
async function clear() {
  if (!await confirm({ title: 'Remove all security events?', description: 'This cannot be undone.', action: 'Remove all' })) return
  await run(() => api.post('/api/securityevents/clear'), 'Security events removed')
  page.value = 1
  reload()
}
</script>

<template>
  <BanDialog v-model="banning" @banned="reload" />
  <PageHeader title="Security Events" description="What WAF rules, exploit checks, scan protection, rate limits and threat detection detected. Repeated detections of a client are counted in one row.">
    <Button variant="outline" @click="reload">Refresh</Button>
    <Button variant="destructive-soft" :disabled="!data?.Total" @click="clear">Clear</Button>
  </PageHeader>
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
          </div>
          <div class="text-muted-foreground mt-1.5 text-[0.8125rem] break-words">{{ row.Detail }}</div>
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
    <PageButtons v-model="page" :pages="data?.Pages ?? 1" />
  </SectionCard>
</template>
