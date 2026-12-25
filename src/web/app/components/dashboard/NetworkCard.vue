<script setup lang="ts">
import { VisArea, VisAxis, VisLine, VisXYContainer } from '@unovis/vue'
import { computed } from 'vue'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import type { ChartConfig } from '@/components/ui/chart'
import { ChartContainer } from '@/components/ui/chart'
import type { NetworkSample } from '@/composables/useNetworkStream'
import { formatBitrate } from '@/lib/format'

const props = defineProps<{
  title: string
  field: 'RX' | 'TX'
  color: string
  samples: NetworkSample[]
}>()

const config = computed<ChartConfig>(() => ({ value: { label: props.title, color: props.color } }))
const current = computed(() => formatBitrate(props.samples.at(-1)?.[props.field] ?? 0))
const x = (sample: NetworkSample) => sample.Time
const y = (sample: NetworkSample) => sample[props.field]
const clock = (time: number | Date) =>
  new Date(time).toLocaleTimeString([], { hour12: false })
</script>

<template>
  <Card>
    <CardHeader>
      <CardDescription>{{ title }}</CardDescription>
      <CardTitle class="text-2xl tabular-nums">
        {{ current }}
      </CardTitle>
    </CardHeader>
    <CardContent class="flex-1">
      <ChartContainer :config="config" class="aspect-auto h-44">
        <VisXYContainer :data="samples" :y-domain-min-constraint="[0, 0]" :y-domain-max-constraint="[1000, undefined]" :duration="0">
          <VisArea :x="x" :y="y" :color="color" :opacity="0.15" :duration="0" />
          <VisLine :x="x" :y="y" :color="color" :line-width="2" :duration="0" />
          <VisAxis type="x" :num-ticks="4" :tick-format="clock" :grid-line="false" :domain-line="false" :tick-line="false" :duration="0" />
          <VisAxis type="y" :num-ticks="4" :tick-format="(value: number | Date) => formatBitrate(Number(value))" :domain-line="false" :tick-line="false" :duration="0" />
        </VisXYContainer>
      </ChartContainer>
    </CardContent>
  </Card>
</template>
