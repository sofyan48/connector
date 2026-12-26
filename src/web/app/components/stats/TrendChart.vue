<script setup lang="ts" generic="T extends { Label: string }">
import { VisArea, VisAxis, VisLine, VisXYContainer } from '@unovis/vue'
import { computed } from 'vue'
import type { ChartConfig } from '@/components/ui/chart'
import { ChartContainer, ChartCrosshair, ChartTooltip, ChartTooltipContent, componentToString } from '@/components/ui/chart'

/** Lines over time, the first one with a filled area */
const props = defineProps<{
  points: T[]
  series: { key: keyof T & string, label: string, color: string }[]
  /** Text of a point on the time axis */
  label: (point: T) => string
  format: (value: number) => string
}>()
const config = computed<ChartConfig>(() => Object.fromEntries(props.series.map(({ key, label, color }) => [key, { label, color }])))
const x = (_: T, index: number) => index
const value = (point: T, key: keyof T) => (point[key] ?? undefined) as number | undefined
const colors = computed(() => props.series.map(({ color }) => color))
const tooltip = computed(() => componentToString(config.value, ChartTooltipContent, {
  labelFormatter: index => props.points[Number(index)] ? props.label(props.points[Number(index)]!) : '',
}))
// Few points need no ticks between them
const ticks = computed(() => Math.min(props.points.length, 7))
const tickLabel = (index: number | Date) => {
  const point = props.points[Number(index)]
  return point ? props.label(point) : ''
}
</script>

<template>
  <div class="flex min-w-0 flex-col gap-3">
    <ul class="flex flex-wrap gap-x-5 gap-y-1 text-sm">
      <li v-for="line in series" :key="line.key" class="flex items-center gap-1.5">
        <span aria-hidden="true" class="h-0.75 w-3.5 rounded-full" :style="{ background: line.color }" /> {{ line.label }}
      </li>
    </ul>
    <ChartContainer :config="config" class="aspect-auto h-56">
      <VisXYContainer :data="points" :y-domain-min-constraint="[0, 0]" :y-domain-max-constraint="[1, undefined]">
        <VisArea :x="x" :y="(point: T) => value(point, series[0]!.key)" :color="series[0]!.color" :opacity="0.12" />
        <VisLine v-for="line in series" :key="line.key" :x="x" :y="(point: T) => value(point, line.key)" :color="line.color" :line-width="2" />
        <VisAxis type="x" :num-ticks="ticks" :tick-format="tickLabel" :grid-line="false" :domain-line="false" :tick-line="false" />
        <VisAxis type="y" :num-ticks="4" :tick-format="(v: number | Date) => format(Number(v))" :domain-line="false" :tick-line="false" />
        <ChartTooltip />
        <ChartCrosshair :template="tooltip" :color="colors" />
      </VisXYContainer>
    </ChartContainer>
  </div>
</template>
