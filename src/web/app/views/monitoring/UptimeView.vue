<script setup lang="ts">
import { computed } from 'vue'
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
  <UptimeTarget v-for="target in targets" :key="target.id" :records="target.records" />
</template>
