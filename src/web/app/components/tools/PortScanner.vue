<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import DataTable from '@/components/common/DataTable.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import { TableCell } from '@/components/ui/table'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

const props = defineProps<{ ip?: string }>()
const address = ref(props.ip ?? '')
const scanned = ref('')
const ports = shallowRef<{ Port: number }[]>()
async function scan() {
  scanned.value = address.value.trim()
  ports.value = undefined
  if (!await run(async () => {
    ports.value = await api.get<{ Port: number }[] | null>('/api/tools/portscan', { ip: scanned.value }, 30 * 60_000) ?? []
  })) scanned.value = ''
}
// IPv6 addresses need brackets in a link
const host = (port: number) => `${scanned.value.includes(':') ? `[${scanned.value}]` : scanned.value}:${port}`
</script>

<template>
  <SectionCard title="Port scanner" description="Finds the open TCP ports of an IP address">
    <Notice kind="warning">Only scan addresses that you own or have permission to scan. A scan without permission may count as an attack.</Notice>
    <div class="grid items-end gap-4 sm:grid-cols-[1fr_auto]">
      <TextField v-model="address" label="IP address" placeholder="192.168.1.10" />
      <ActionButton :disabled="!address.trim()" :action="scan">Scan ports</ActionButton>
    </div>
    <DataTable v-if="scanned" :columns="['Open port', 'Address']" :rows="ports" empty="No open port found">
      <template #default="{ row }">
        <TableCell class="font-mono font-medium">{{ row.Port }}</TableCell>
        <TableCell><a :href="`http://${host(row.Port)}`" target="_blank" rel="noopener noreferrer" class="font-mono text-[0.8125rem] hover:underline">{{ host(row.Port) }}</a></TableCell>
      </template>
    </DataTable>
  </SectionCard>
</template>
