<script setup lang="ts">
import DataTable from '@/components/common/DataTable.vue'
import ListPager from '@/components/common/ListPager.vue'
import Notice from '@/components/common/Notice.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { usePagedList } from '@/composables/usePagedList'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { countryName } from '@/lib/format'

interface Client { IpAddr: string, Count: number, CountryCode: string, Banned?: boolean }

/** The busiest clients of today, with a button to add them to the blacklist of a rule */
const props = defineProps<{ rule: string, enabled: boolean }>()
const clients = usePagedList<Client>('/api/quickban/list', { params: () => ({ min: 100, id: props.rule }) })

async function toggle(client: Client) {
  await run(() => api.post(`/api/blacklist/ip/${client.Banned ? 'remove' : 'add'}`, { ip: client.IpAddr, id: props.rule }), `${client.IpAddr} ${client.Banned ? 'unbanned' : 'banned'}`)
  clients.reload()
}
</script>

<template>
  <SectionCard title="Quick ban" description="Clients with at least 100 requests today. Banning adds the address to the blacklist of this rule.">
    <template #action><Button variant="outline" size="sm" @click="clients.reload">Refresh</Button></template>
    <Notice v-if="!enabled" kind="warning">Enable the blacklist of this rule first. Bans have no effect without it.</Notice>
    <SearchInput v-model="clients.search" placeholder="Search addresses" />
    <DataTable :columns="['IP address', 'Requests', 'Country', '']" :rows="clients.rows" :error="clients.error" :row-key="row => row.IpAddr" :empty="clients.search ? 'No client matches your search' : 'No client with that many requests today'">
      <template #default="{ row }">
        <TableCell class="font-mono font-medium">{{ row.IpAddr }}</TableCell>
        <TableCell class="font-medium tabular-nums">{{ row.Count.toLocaleString() }}</TableCell>
        <TableCell>{{ row.CountryCode ? countryName(row.CountryCode) : 'LAN or reserved' }}</TableCell>
        <TableCell>
          <Button size="sm" :variant="row.Banned ? 'success' : 'destructive-soft'" :disabled="!enabled" @click="toggle(row)">{{ row.Banned ? 'Unban' : 'Ban' }}</Button>
        </TableCell>
      </template>
    </DataTable>
    <ListPager v-model:page="clients.page" v-model:size="clients.pageSize" :total="clients.total" :pages="clients.pages" />
  </SectionCard>
</template>
