<script setup lang="ts">
import { CheckIcon } from '@lucide/vue'
import { computed, reactive, ref, shallowRef } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import DataTable from '@/components/common/DataTable.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { ipToNumber, isIPv4, isPrivateIPv4, subnet } from '@/lib/network'

interface Host { IP: string, Ping: number, Hostname: string, HttpPortDetected: boolean, HttpsPortDetected: boolean }
const emit = defineEmits<{ scanPorts: [ip: string] }>()

const form = reactive({ subnet: '', cidr: '', start: '', end: '' })
const { data: subnets } = useResource(async () => (await api.get<{ Name: string, IPs: string[] | null }[] | null>('/api/stats/listnic') ?? [])
  .flatMap(({ Name, IPs }) => (IPs ?? []).filter(ip => subnet(ip)).map(ip => ({ value: ip, label: `${Name}, ${ip}` }))))
function fill(address: string | undefined) {
  const range = subnet(address ?? '')
  if (range) Object.assign(form, { cidr: range.cidr, start: range.start, end: range.end })
}

const hosts = shallowRef<Host[]>()
const scanning = ref(false)
const showOffline = ref(false)
const visible = computed(() => showOffline.value ? hosts.value : hosts.value?.filter(host => host.Ping >= 0))
const online = computed(() => hosts.value?.filter(host => host.Ping >= 0).length ?? 0)
async function scan(byCidr: boolean) {
  await run(async () => {
    let first = form.start.trim()
    let size: number
    if (byCidr) {
      const range = subnet(form.cidr)
      if (!range) throw new Error('Enter a range such as 192.168.1.0/24')
      first = range.start
      size = range.size
    }
    else {
      if (!isIPv4(first) || !isIPv4(form.end.trim())) throw new Error('Enter the first and the last IPv4 address')
      size = ipToNumber(form.end.trim()) - ipToNumber(first) + 1
    }
    const warning = !isPrivateIPv4(first)
      ? 'These are public addresses. Only scan networks that you own or have permission to scan.'
      : size > 1024 ? `The range has ${size.toLocaleString('en')} addresses, so the scan may take a long time.` : ''
    if (warning && !await confirm({ title: 'Scan this range?', description: warning, action: 'Scan', destructive: false })) return
    scanning.value = true
    hosts.value = undefined
    try {
      hosts.value = await api.post<Host[] | null>('/api/tools/ipscan', byCidr ? { cidr: form.cidr.trim() } : { start: first, end: form.end.trim() }, 30 * 60_000) ?? []
    }
    finally {
      scanning.value = false
    }
  })
}
</script>

<template>
  <SectionCard title="IP scanner" description="Finds devices in a local network with a ping to each address">
    <SelectField v-model="form.subnet" label="Connected subnet" :options="[{ value: '', label: 'Select a subnet to fill in the ranges' }, ...(subnets ?? [])]" @update:model-value="fill" />
    <div class="grid items-end gap-4 sm:grid-cols-[1fr_1fr_auto]">
      <TextField v-model="form.start" label="First address" placeholder="192.168.1.1" />
      <TextField v-model="form.end" label="Last address" placeholder="192.168.1.254" />
      <ActionButton :disabled="scanning" :action="() => scan(false)">Scan range</ActionButton>
    </div>
    <div class="grid items-end gap-4 sm:grid-cols-[1fr_auto]">
      <TextField v-model="form.cidr" label="CIDR" placeholder="192.168.1.0/24" />
      <ActionButton :disabled="scanning" :action="() => scan(true)">Scan CIDR</ActionButton>
    </div>
    <template v-if="hosts || scanning">
      <div v-if="hosts?.length && hosts.length <= 1024" class="flex flex-col gap-3">
        <p class="font-medium">{{ online }} of {{ hosts.length }} addresses answered</p>
        <div class="grid grid-cols-[repeat(auto-fill,minmax(0.875rem,1fr))] gap-1" aria-hidden="true">
          <span v-for="host in hosts" :key="host.IP" class="h-3.5 rounded-[3px]" :class="host.Ping >= 0 ? 'bg-mark-success' : 'bg-muted'" :title="`${host.IP}: ${host.Ping >= 0 ? `${host.Ping} ms` : 'offline'}`" />
        </div>
      </div>
      <SwitchField v-model="showOffline" label="Show offline addresses" />
      <DataTable :columns="['Address', 'Ping', 'Hostname', 'HTTP', 'HTTPS', '']" :rows="visible" :row-key="row => row.IP" empty="No device answered in this range">
        <template #default="{ row }">
          <TableCell class="font-mono font-medium">{{ row.IP }}</TableCell>
          <TableCell>{{ row.Ping >= 0 ? `${row.Ping} ms` : 'Offline' }}</TableCell>
          <TableCell>{{ row.Hostname }}</TableCell>
          <TableCell><CheckIcon v-if="row.HttpPortDetected" class="text-success size-4" aria-label="Yes" /></TableCell>
          <TableCell><CheckIcon v-if="row.HttpsPortDetected" class="text-success size-4" aria-label="Yes" /></TableCell>
          <TableCell><Button v-if="row.Ping >= 0" variant="outline" size="sm" @click="emit('scanPorts', row.IP)">Scan ports</Button></TableCell>
        </template>
      </DataTable>
    </template>
  </SectionCard>
</template>
