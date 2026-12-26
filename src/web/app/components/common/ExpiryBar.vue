<script setup lang="ts">
import { computed } from 'vue'

/** The time a certificate has left, on a scale of the usual 90 days */
const props = defineProps<{ days: number, date: string }>()
const expired = computed(() => props.days <= 0)
const width = computed(() => expired.value ? 100 : Math.max(Math.min(props.days / 90, 1) * 100, 3))
</script>

<template>
  <div class="flex min-w-48 flex-col gap-1.5">
    <div class="flex items-baseline justify-between gap-4">
      <span class="font-medium" :class="expired ? 'text-destructive' : days <= 30 ? 'text-warning' : ''">{{ expired ? 'Expired' : `${days} day${days === 1 ? '' : 's'} left` }}</span>
      <span class="text-muted-foreground text-[0.8125rem]">{{ date }}</span>
    </div>
    <span aria-hidden="true" class="bg-muted h-2 overflow-hidden rounded-full"><span class="block h-full rounded-full" :class="expired ? 'bg-mark-destructive' : days <= 30 ? 'bg-mark-warning' : 'bg-mark-success'" :style="{ width: `${width}%` }" /></span>
  </div>
</template>
