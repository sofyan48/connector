<script setup lang="ts">
import DataTable from '@/components/common/DataTable.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { useResource } from '@/composables/useResource'
import { api } from '@/lib/api'

const { data, error, loading, reload } = useResource(async () => await api.get<{ Name: string, ID: number, IPs: string[] | null }[] | null>('/api/stats/listnic') ?? [])
</script>

<template>
  <PageHeader title="Network interfaces" description="Network interfaces of this server"><Button variant="outline" :disabled="loading" @click="reload">Refresh</Button></PageHeader>
  <SectionCard title="Interfaces">
    <DataTable :columns="['Name', 'ID', 'IP addresses']" :rows="data" :error="error" :row-key="row => row.ID">
      <template #default="{ row }">
        <TableCell class="font-medium">{{ row.Name }}</TableCell>
        <TableCell>{{ row.ID }}</TableCell>
        <TableCell class="break-all whitespace-pre-line">{{ row.IPs?.length ? row.IPs.join('\n') : 'Not connected' }}</TableCell>
      </template>
    </DataTable>
  </SectionCard>
</template>
