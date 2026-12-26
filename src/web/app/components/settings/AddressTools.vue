<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { TableCell } from '@/components/ui/table'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { ipToNumber, isIPv4, numberToIp } from '@/lib/network'
import { countryLabel } from '@/lib/stats'
import FormCard from './FormCard.vue'

function network(ip: string, prefix: number) {
  const size = 2 ** (32 - prefix)
  const first = Math.floor(ipToNumber(ip) / size) * size
  return { first, last: first + size - 1 }
}
const start = ref('')
const end = ref('')
const cidr = computed(() => {
  const [a, b] = [start.value.trim(), end.value.trim()]
  if (!isIPv4(a) || !isIPv4(b)) return ''
  if (ipToNumber(a) > ipToNumber(b)) return 'The first address is higher than the last one'
  let prefix = 32
  while (network(a, prefix).last < ipToNumber(b)) prefix--
  const { first, last } = network(a, prefix)
  return `${numberToIp(first)}/${prefix}, covers ${numberToIp(first)} to ${numberToIp(last)}`
})
const cidrInput = ref('')
const range = computed(() => {
  const [ip = '', bits = ''] = cidrInput.value.trim().split('/')
  if (!isIPv4(ip) || !/^\d{1,2}$/.test(bits) || Number(bits) > 32) return ''
  const { first, last } = network(ip, Number(bits))
  return `${numberToIp(first)} to ${numberToIp(last)}`
})

const ip = ref('')
const result = shallowRef<{ countryIsoCode: string, rules: { id: string, name: string, allowed: boolean }[] | null }>()
const lookup = () => run(async () => {
  result.value = undefined
  result.value = await api.get('/api/info/ipcheck', { ip: ip.value.trim() })
})
</script>

<template>
  <FormCard title="Check an IP address" action="Look up" :submit="lookup">
    <template #default>
      <TextField v-model="ip" label="IPv4 or IPv6 address" required placeholder="1.1.1.1" description="Shows its country, estimated by DB-IP, and which access rules let it through" />
      <template v-if="result">
        <p class="text-sm">Country: <strong>{{ result.countryIsoCode ? `${countryLabel(result.countryIsoCode)} (${result.countryIsoCode.toUpperCase()})` : 'Unknown' }}</strong></p>
        <DataTable :columns="['Access rule', 'ID', 'Result']" :rows="result.rules ?? []" :row-key="row => row.id" empty="No access rule">
          <template #default="{ row }">
            <TableCell class="font-medium">{{ row.name }}</TableCell>
            <TableCell class="text-muted-foreground font-mono text-xs">{{ row.id }}</TableCell>
            <TableCell><Badge :variant="row.allowed ? 'success' : 'destructive'">{{ row.allowed ? 'Allowed' : 'Denied' }}</Badge></TableCell>
          </template>
        </DataTable>
      </template>
    </template>
  </FormCard>
  <div class="grid gap-5 *:min-w-0 lg:grid-cols-2">
    <SectionCard title="IP range to CIDR" description="The result can cover more addresses than the range. Use smaller ranges to be exact.">
      <TextField v-model="start" label="First address" placeholder="192.168.1.10" />
      <TextField v-model="end" label="Last address" placeholder="192.168.1.90" />
      <output class="bg-info-soft text-info rounded-lg px-4 py-3 font-mono text-[0.8125rem] font-medium">{{ cidr || 'Enter both addresses' }}</output>
    </SectionCard>
    <SectionCard title="CIDR to IP range">
      <TextField v-model="cidrInput" label="CIDR" placeholder="192.168.1.0/24" />
      <output class="bg-info-soft text-info rounded-lg px-4 py-3 font-mono text-[0.8125rem] font-medium">{{ range || 'Enter a CIDR' }}</output>
    </SectionCard>
  </div>
</template>
