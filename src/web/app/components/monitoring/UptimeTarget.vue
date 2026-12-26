<script lang="ts">
export interface UptimeRecord {
  /** Unix time in seconds */
  Timestamp: number
  ID: string
  Name: string
  URL: string
  Protocol: string
  Online: boolean
  StatusCode: number
  /** Milliseconds */
  Latency: number
}
</script>

<script setup lang="ts">
import { computed, ref } from 'vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { statusLabel } from '@/lib/stats'

const props = defineProps<{ records: UptimeRecord[] }>()
const latest = computed(() => props.records.at(-1)!)
const failed = (record: UptimeRecord) => record.StatusCode >= 500 || (!record.Online && record.StatusCode === 0)
const uptime = computed(() => props.records.filter(record => !failed(record)).length / props.records.length * 100)

function state(record: UptimeRecord) {
  if (record.StatusCode === 0 && !record.Online) return { text: 'Unreachable', color: 'bg-mark-destructive', variant: 'destructive' as const }
  if (record.StatusCode >= 500) return { text: statusLabel(record.StatusCode), color: 'bg-mark-warning', variant: 'warning' as const }
  if (record.StatusCode >= 400) return { text: `Online, ${statusLabel(record.StatusCode)}`, color: 'bg-chart-1', variant: 'info' as const }
  return { text: 'Online', color: 'bg-mark-success', variant: 'success' as const }
}
const hint = computed(() => {
  const { Online, StatusCode } = latest.value
  if (StatusCode >= 500) return 'The server responds, but with an error.'
  if (Online && StatusCode >= 400) return `The server is online and answers with status code ${StatusCode}.`
  return ''
})

// The newest check unless the user selects another one. Counted from the end, as old checks are dropped.
const fromEnd = ref(0)
const selected = computed(() => props.records.at(-1 - fromEnd.value) ?? latest.value)
const describe = (record: UptimeRecord) => `${new Date(record.Timestamp * 1000).toLocaleString()}: ${state(record).text}, ${record.Latency} ms`
function select(event: PointerEvent) {
  const bar = event.currentTarget as HTMLElement
  const { left, width } = bar.getBoundingClientRect()
  const index = Math.min(Math.max(Math.floor((event.clientX - left) / width * props.records.length), 0), props.records.length - 1)
  fromEnd.value = props.records.length - 1 - index
}
function move(event: KeyboardEvent) {
  const step = { ArrowLeft: 1, ArrowRight: -1 }[event.key]
  if (!step) return
  event.preventDefault()
  fromEnd.value = Math.min(Math.max(fromEnd.value + step, 0), props.records.length - 1)
}
</script>

<template>
  <SectionCard :title="latest.Name">
    <template #description><a :href="latest.URL" target="_blank" rel="noopener" class="font-mono text-[0.8125rem] break-all hover:underline">{{ latest.URL }}</a></template>
    <template #action>
      <div class="flex items-center gap-3">
        <span class="text-lg font-semibold tabular-nums">{{ uptime.toFixed(2) }}%</span>
        <StatusBadge :variant="state(latest).variant">{{ state(latest).text }}</StatusBadge>
      </div>
    </template>
    <div class="flex flex-col gap-3">
      <div
        class="focus-visible:ring-ring flex h-10 cursor-pointer rounded-md outline-none focus-visible:ring-2 focus-visible:ring-offset-4 focus-visible:ring-offset-card"
        role="slider"
        tabindex="0"
        aria-label="Checks"
        aria-valuemin="1"
        :aria-valuemax="records.length"
        :aria-valuenow="records.length - fromEnd"
        :aria-valuetext="describe(selected)"
        @pointerdown="select"
        @keydown="move"
      >
        <span v-for="(record, index) in records" :key="record.Timestamp + index" class="min-w-0 flex-1 rounded-[3px]" :class="[state(record).color, { 'opacity-40': record !== selected && fromEnd > 0, 'mr-px sm:mr-0.75': records.length <= 100 }]" :title="describe(record)" />
      </div>
      <p class="text-muted-foreground text-sm">{{ describe(selected) }}</p>
      <p v-if="hint" class="text-sm">{{ hint }}</p>
    </div>
  </SectionCard>
</template>
