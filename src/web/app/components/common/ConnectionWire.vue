<script lang="ts">
export type WireState = 'ok' | 'warning' | 'error' | 'off' | 'unknown'
</script>

<script setup lang="ts">
/** The line between two ends of a connection. A dashed one carries no traffic. */
withDefaults(defineProps<{ state?: WireState, label?: string }>(), { state: 'ok' })
const colors: Record<WireState, string> = { ok: 'text-mark-success', warning: 'text-mark-warning', error: 'text-mark-destructive', off: 'text-mark-off', unknown: 'text-chart-1' }
</script>

<template>
  <div class="flex min-w-20 flex-col gap-1">
    <span aria-hidden="true" class="flex items-center" :class="colors[state]">
      <span class="size-2 shrink-0 rounded-full border-2 border-current" />
      <span class="flex-1 border-t-2 border-current" :class="{ 'border-dashed': state === 'off' }" />
      <span class="size-2.5 shrink-0 rounded-full bg-current" />
    </span>
    <span v-if="label" class="text-muted-foreground text-center text-xs whitespace-nowrap">{{ label }}</span>
  </div>
</template>
