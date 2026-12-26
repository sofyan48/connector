<script setup lang="ts">
defineProps<{
  /** `share` is the length of the bar in percent */
  rows: { label: string, value: string, share: number }[]
}>()
</script>

<template>
  <ul v-if="rows.length" class="flex flex-col gap-1.5">
    <li v-for="row in rows" :key="row.label" class="relative flex justify-between gap-4 overflow-hidden rounded-md px-3 py-2 text-sm">
      <span aria-hidden="true" class="bg-info-soft absolute inset-y-0 left-0 rounded-md" :style="{ width: `${Math.min(row.share, 100)}%` }" />
      <span class="relative min-w-0 truncate" :title="row.label">{{ row.label }}</span>
      <span class="relative shrink-0 font-medium tabular-nums">{{ row.value }}</span>
    </li>
  </ul>
  <p v-else class="text-muted-foreground text-sm">
    No data recorded today
  </p>
</template>
