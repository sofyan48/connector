<script setup lang="ts" generic="T">
import { Skeleton } from '@/components/ui/skeleton'
import { Table, TableBody, TableEmpty, TableHead, TableHeader, TableRow } from '@/components/ui/table'

/** A table with loading, error and empty states. The slot renders the cells of a row. */
defineProps<{
  /** Column names. An empty name is a column of buttons, a hidden one is only read out. */
  columns: (string | { hidden: string })[]
  rows?: T[] | null
  rowKey?: (row: T, index: number) => string | number
  empty?: string
  error?: string
}>()
defineSlots<{ default: (props: { row: T, index: number }) => unknown }>()
</script>

<template>
  <Table>
    <TableHeader>
      <TableRow>
        <TableHead v-for="(column, index) in columns" :key="index" :class="{ 'w-0': !column }">
          <span v-if="typeof column === 'string'" :class="{ 'sr-only': !column }">{{ column || 'Actions' }}</span>
          <span v-else class="sr-only">{{ column.hidden }}</span>
        </TableHead>
      </TableRow>
    </TableHeader>
    <TableBody>
      <TableEmpty v-if="error" :colspan="columns.length" class="text-destructive whitespace-normal">
        {{ error }}
      </TableEmpty>
      <TableEmpty v-else-if="!rows" :colspan="columns.length">
        <Skeleton class="h-4 w-48" />
      </TableEmpty>
      <TableEmpty v-else-if="!rows.length" :colspan="columns.length" class="text-muted-foreground whitespace-normal">
        {{ empty ?? 'Nothing here yet' }}
      </TableEmpty>
      <template v-else>
        <TableRow v-for="(row, index) in rows" :key="rowKey ? rowKey(row, index) : index">
          <slot :row="row" :index="index" />
        </TableRow>
      </template>
    </TableBody>
  </Table>
</template>
