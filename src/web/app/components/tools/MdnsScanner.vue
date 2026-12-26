<script setup lang="ts">
import { RefreshCwIcon } from '@lucide/vue'
import { ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import { TableCell } from '@/components/ui/table'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { MdnsHost } from '@/lib/tools'
import { listMdnsHosts } from '@/lib/tools'

const domain = ref('')
const { data, error, loading, reload } = useResource(listMdnsHosts)
async function discover() {
  await run(async () => {
    data.value = await api.post<MdnsHost[] | null>('/api/mdns/discover', { domain: domain.value.trim() }, 60_000) ?? []
    error.value = ''
  })
}
</script>

<template>
  <SectionCard title="mDNS discovery" description="Devices in the network that announce themselves with multicast DNS">
    <template #action><IconButton :icon="RefreshCwIcon" label="Refresh" :pending="loading" @click="reload" /></template>
    <DataTable :columns="['Hostname', 'IP address', 'MAC address', 'Model', 'Vendor']" :rows="data" :error="error" empty="No device found">
      <template #default="{ row }">
        <TableCell><a :href="`http://${row.HostName}:${row.Port}`" target="_blank" rel="noopener noreferrer" class="font-semibold hover:underline">{{ row.HostName }}</a></TableCell>
        <TableCell class="font-mono text-[0.8125rem] whitespace-pre-line">{{ (row.IPv4 ?? []).join('\n') }}</TableCell>
        <TableCell class="font-mono text-[0.8125rem] whitespace-pre-line">{{ (row.MacAddr ?? []).join('\n').trim() || 'Not supported' }}</TableCell>
        <TableCell>{{ row.Model }}</TableCell>
        <TableCell>{{ row.Vendor }}</TableCell>
      </template>
    </DataTable>
    <div class="grid items-end gap-4 sm:grid-cols-[1fr_auto]">
      <TextField v-model="domain" label="Scan with a domain filter" placeholder="domain.example.com" />
      <ActionButton variant="outline" :disabled="!!error" :action="discover">Discover (about 30 s)</ActionButton>
    </div>
  </SectionCard>
</template>
