<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { TableCell } from '@/components/ui/table'
import type { RankedList } from '@/lib/stats'

/** Every entry of a list, with a search */
const props = withDefaults(defineProps<{
  title: string
  note?: string
  list?: RankedList
  error?: string
  label?: (key: string) => string
}>(), { label: (key: string) => key })
const open = defineModel<boolean>('open', { required: true })
const search = ref('')
watch(open, () => search.value = '')

const withHost = computed(() => props.list?.Items?.some(item => item.Host !== undefined))
const rows = computed(() => {
  const text = search.value.trim().toLowerCase()
  return props.list && (props.list.Items ?? []).filter(item => `${props.label(item.Key)} ${item.Host ?? ''}`.toLowerCase().includes(text))
})
const hidden = computed(() => Math.max((props.list?.Distinct ?? 0) - (props.list?.Items?.length ?? 0), 0))
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="flex max-h-[calc(100svh-2rem)] flex-col sm:max-w-3xl">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
        <DialogDescription>
          {{ note }}
          <template v-if="hidden">Showing the top {{ list!.Items?.length }} of {{ list!.Distinct }} entries.</template>
          <template v-else-if="!note">All entries of the selected period.</template>
        </DialogDescription>
      </DialogHeader>
      <SearchInput v-model="search" placeholder="Filter" />
      <div class="min-h-0 overflow-y-auto">
        <DataTable :columns="['Name', ...(withHost ? ['Domain'] : []), 'Requests', 'Share']" :rows="rows" :error="error" empty="No matching entry">
          <template #default="{ row }">
            <TableCell class="break-all whitespace-normal">{{ label(row.Key) }}</TableCell>
            <TableCell v-if="withHost" class="break-all whitespace-normal">{{ row.Host || '(no host)' }}</TableCell>
            <TableCell class="tabular-nums">{{ row.Count.toLocaleString('en') }}</TableCell>
            <TableCell class="tabular-nums">{{ list!.Total ? (row.Count / list!.Total * 100).toFixed(1) : 0 }}%</TableCell>
          </template>
        </DataTable>
      </div>
    </DialogContent>
  </Dialog>
</template>
