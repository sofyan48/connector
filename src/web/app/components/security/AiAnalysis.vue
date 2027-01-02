<script setup lang="ts">
import type { EventAnalysis } from '@/lib/securityEvents'
import { SparklesIcon } from '@lucide/vue'
import { useIntervalFn } from '@vueuse/core'
import { computed, ref } from 'vue'
import SectionCard from '@/components/common/SectionCard.vue'
import AiResult from '@/components/security/AiResult.vue'
import { Button } from '@/components/ui/button'
import { analyzeEvent } from '@/lib/eventAnalysis'

/** The AI analysis on the page of an event */
const props = defineProps<{ id: string, enabled: boolean, running: boolean, analysis?: EventAnalysis | null, count: number }>()
const emit = defineEmits<{ change: [] }>()
const pending = ref(false)
const busy = computed(() => pending.value || props.running)

async function analyze() {
  pending.value = true
  if (await analyzeEvent(props.id)) emit('change')
  pending.value = false
}
// Started before this page was opened
useIntervalFn(() => props.running && !pending.value && emit('change'), 3000)
</script>

<template>
  <SectionCard title="AI analysis" :description="analysis ? `${analysis.Model}, ${new Date(analysis.Time).toLocaleString()}` : undefined">
    <template v-if="enabled" #action>
      <Button size="sm" :variant="analysis ? 'outline' : 'default'" :disabled="busy" @click="analyze"><SparklesIcon data-icon="inline-start" /> {{ analysis ? 'Analyze again' : 'Analyze with AI' }}</Button>
    </template>
    <AiResult :enabled="enabled" :running="busy" :analysis="analysis" :count="count" />
  </SectionCard>
</template>
