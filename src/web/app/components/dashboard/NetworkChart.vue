<script setup lang="ts">
import { VisArea, VisAxis, VisLine, VisXYContainer } from '@unovis/vue'
import type { ChartConfig } from '@/components/ui/chart'
import { ChartContainer } from '@/components/ui/chart'
import type { NetworkSample } from '@/composables/useNetworkStream'
import { formatBitrate } from '@/lib/format'

/** The network traffic of this server right now */
const props = defineProps<{ samples: NetworkSample[] }>()

const config: ChartConfig = {
  RX: { label: 'Network in', color: 'var(--chart-1)' },
  TX: { label: 'Network out', color: 'var(--chart-2)' },
}
const fields = [
  { key: 'RX', label: 'Network in', color: 'var(--chart-1)' },
  { key: 'TX', label: 'Network out', color: 'var(--chart-2)' },
] as const
const current = (field: 'RX' | 'TX') => formatBitrate(props.samples.at(-1)?.[field] ?? 0)
const x = (sample: NetworkSample) => sample.Time
const clock = (time: number | Date) => new Date(time).toLocaleTimeString([], { hour12: false })
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3">
    <dl class="flex flex-wrap gap-x-6 gap-y-1">
      <div v-for="field in fields" :key="field.key" class="flex items-center gap-2">
        <span aria-hidden="true" class="h-0.75 w-3.5 rounded-full" :style="{ background: field.color }" />
        <dt class="text-muted-foreground">{{ field.label }}</dt>
        <dd class="font-medium tabular-nums">{{ current(field.key) }}</dd>
      </div>
    </dl>
    <ChartContainer :config="config" class="aspect-auto h-52">
      <VisXYContainer :data="samples" :y-domain-min-constraint="[0, 0]" :y-domain-max-constraint="[1000, undefined]" :duration="0">
        <template v-for="field in fields" :key="field.key">
          <VisArea :x="x" :y="(sample: NetworkSample) => sample[field.key]" :color="field.color" :opacity="0.13" :duration="0" />
          <VisLine :x="x" :y="(sample: NetworkSample) => sample[field.key]" :color="field.color" :line-width="2" :duration="0" />
        </template>
        <VisAxis type="x" :num-ticks="4" :tick-format="clock" :grid-line="false" :domain-line="false" :tick-line="false" :duration="0" />
        <VisAxis type="y" :num-ticks="4" :tick-format="(value: number | Date) => formatBitrate(Number(value))" :domain-line="false" :tick-line="false" :duration="0" />
      </VisXYContainer>
    </ChartContainer>
  </div>
</template>
