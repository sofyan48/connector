<script setup lang="ts" generic="T extends { Label: string }">
import { VisArea, VisAxis, VisLine, VisScatter, VisXYContainer } from '@unovis/vue'
import { cn } from 'cn'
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
  /** Height of the chart */
  chartClass?: string
}>()
const config = computed<ChartConfig>(() => Object.fromEntries(props.series.map(({ key, label, color }) => [key, { label, color }])))
const x = (_: T, index: number) => index
const value = (point: T, key: keyof T) => (point[key] ?? undefined) as number | undefined
// An area would drop to 0 where a value is missing
const complete = computed(() => props.points.every(point => value(point, props.series[0]!.key) !== undefined))
/** A value between missing ones has no line, so it gets a dot */
const dots = computed(() => new Map(props.series.map(({ key }) => {
  const has = (index: number) => props.points[index] !== undefined && value(props.points[index], key) !== undefined
  return [key, new Set(props.points.filter((_, index) => has(index) && !has(index - 1) && !has(index + 1)))]
})))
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
    <ChartContainer :config="config" :class="cn('aspect-auto h-56', chartClass)">
      <VisXYContainer :data="points" :y-domain-min-constraint="[0, 0]" :y-domain-max-constraint="[1, undefined]">
        <VisArea v-if="complete" :x="x" :y="(point: T) => value(point, series[0]!.key)" :color="series[0]!.color" :opacity="0.12" />
        <VisLine v-for="line in series" :key="line.key" :x="x" :y="(point: T) => value(point, line.key)" :color="line.color" :line-width="2" />
        <VisScatter v-for="line in series" :key="`dot ${line.key}`" :x="x" :y="(point: T) => value(point, line.key) ?? 0" :size="(point: T) => dots.get(line.key)?.has(point) ? 7 : 0" :color="line.color" />
        <VisAxis type="x" :num-ticks="ticks" :tick-format="tickLabel" :grid-line="false" :domain-line="false" :tick-line="false" />
        <VisAxis type="y" :num-ticks="4" :tick-format="(v: number | Date) => format(Number(v))" :domain-line="false" :tick-line="false" />
        <ChartTooltip />
        <ChartCrosshair :template="tooltip" :color="colors" />
      </VisXYContainer>
    </ChartContainer>
  </div>
</template>
