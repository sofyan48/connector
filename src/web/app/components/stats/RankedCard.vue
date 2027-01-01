<script setup lang="ts">
import { computed, ref } from 'vue'
import RankingList from '@/components/dashboard/RankingList.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import { Button } from '@/components/ui/button'
import { formatCount } from '@/lib/format'
import type { RankedList } from '@/lib/stats'
import RankedDialog from './RankedDialog.vue'

/** The largest entries of a list. "View all" opens a dialog, or tells the parent when `custom` is set. */
const props = withDefaults(defineProps<{
  title: string
  description?: string
  /** Describes the entries in the dialog */
  note?: string
  list: RankedList
  label?: (key: string) => string
  limit?: number
  custom?: boolean
}>(), { label: (key: string) => key, limit: 6 })
const emit = defineEmits<{ all: [] }>()
const open = ref(false)

const share = (count: number) => props.list.Total > 0 ? count / props.list.Total * 100 : 0
const rows = computed(() => {
  const items = (props.list.Items ?? []).slice(0, props.limit).filter(item => item.Count > 0)
  const others = props.list.Total - items.reduce((sum, item) => sum + item.Count, 0)
  return [...items.map(item => ({ label: props.label(item.Key), count: item.Count })), ...(others > 0 ? [{ label: 'Others', count: others }] : [])]
    .map(({ label, count }) => ({ label, value: `${formatCount(count)} (${share(count).toFixed(1)}%)`, share: share(count) }))
})
function viewAll() {
  if (props.custom) emit('all')
  else open.value = true
}
</script>

<template>
  <SectionCard :title="title" :description="description">
    <template v-if="custom || list.Distinct > limit" #action><Button variant="outline" size="sm" :aria-label="`View all: ${title}`" @click="viewAll">View all</Button></template>
    <RankingList v-if="rows.length" :rows="rows" />
    <p v-else class="text-muted-foreground text-sm">No data in this period</p>
    <RankedDialog v-if="!custom" v-model:open="open" :title="title" :note="note" :list="list" :label="label" />
  </SectionCard>
</template>
