<script setup lang="ts">
import { Progress } from '@/components/ui/progress'

defineProps<{
  /** `share` is the length of the bar in percent */
  rows: { label: string, value: string, share: number }[]
}>()
</script>

<template>
  <ul v-if="rows.length" class="flex flex-col gap-3">
    <li v-for="row in rows" :key="row.label" class="flex flex-col gap-1.5">
      <div class="flex justify-between gap-4 text-sm">
        <span class="min-w-0 truncate" :title="row.label">{{ row.label }}</span>
        <span class="text-muted-foreground shrink-0 tabular-nums">{{ row.value }}</span>
      </div>
      <Progress :model-value="Math.min(row.share, 100)" :aria-label="row.label" />
    </li>
  </ul>
  <p v-else class="text-muted-foreground text-sm">
    No data recorded today
  </p>
</template>
