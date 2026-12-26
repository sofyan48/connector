<script setup lang="ts">
import { HeartPulseIcon } from '@lucide/vue'
import { computed } from 'vue'
import InkPanel from '@/components/common/InkPanel.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import UptimeTarget from '@/components/monitoring/UptimeTarget.vue'
import type { UptimeRecord } from '@/components/monitoring/UptimeTarget.vue'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { usePolling } from '@/composables/usePolling'

const { data, error, refresh } = usePolling<Record<string, UptimeRecord[] | null> | null>('/api/utm/list', 60_000)
const targets = computed(() => Object.entries(data.value ?? {})
  .flatMap(([id, records]) => records?.length ? [{ id, records }] : [])
  // Offline ones first
  .sort((a, b) => Number(a.records.at(-1)!.Online) - Number(b.records.at(-1)!.Online) || a.records[0]!.Name.localeCompare(b.records[0]!.Name)))
const summary = computed(() => {
  const latest = targets.value.map(({ records }) => records.at(-1)!)
  const offline = latest.filter(record => !record.Online && record.StatusCode < 500).length
  const failing = latest.filter(record => record.StatusCode >= 500).length
  return { healthy: latest.length - offline - failing, note: [offline && `${offline} unreachable`, failing && `${failing} with server errors`].filter(Boolean).join(', ') }
})
const legend = [['Online', 'bg-mark-success'], ['Online, 4xx answer', 'bg-chart-1'], ['Server error', 'bg-mark-warning'], ['Unreachable', 'bg-mark-destructive']] as const
</script>

<template>
  <PageHeader title="Uptime" description="Online state of the upstream servers. Set the check of each host in its Upstreams tab.">
    <Button variant="outline" @click="refresh">Refresh</Button>
  </PageHeader>
  <Notice v-if="error" kind="error" title="The uptime monitor is not available">It may still be starting, so try again in a moment. {{ error }}</Notice>
  <Skeleton v-else-if="data === undefined" class="h-64" />
  <Notice v-else-if="!targets.length" title="Nothing to monitor yet">
    Add a host with the uptime monitor enabled. The first result appears after its first check.
  </Notice>
  <template v-else>
    <InkPanel aria-label="Summary">
      <div class="flex flex-wrap items-center gap-x-10 gap-y-4">
        <div class="flex flex-[1_1_16rem] items-center gap-4.5">
          <HeartPulseIcon class="text-primary size-8 shrink-0" :stroke-width="1.8" />
          <div>
            <p class="text-2xl font-semibold tracking-tight tabular-nums">{{ summary.healthy }} of {{ targets.length }} healthy</p>
            <p class="text-muted-foreground">{{ summary.note || 'All upstream servers answer' }}</p>
          </div>
        </div>
        <ul class="flex flex-wrap gap-x-5 gap-y-2">
          <li v-for="[label, color] in legend" :key="label" class="flex items-center gap-2"><span aria-hidden="true" class="size-2.5 rounded-[3px]" :class="color" /> {{ label }}</li>
        </ul>
      </div>
    </InkPanel>
    <div class="grid gap-5 *:min-w-0 xl:grid-cols-2">
      <UptimeTarget v-for="target in targets" :key="target.id" :records="target.records" />
    </div>
  </template>
</template>
