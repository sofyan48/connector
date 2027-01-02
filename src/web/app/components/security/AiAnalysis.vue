<script setup lang="ts">
import type { EventAnalysis } from '@/lib/securityEvents'
import { SparklesIcon } from '@lucide/vue'
import { useIntervalFn } from '@vueuse/core'
import { computed, ref, useTemplateRef } from 'vue'
import SectionCard from '@/components/common/SectionCard.vue'
import AiResult from '@/components/security/AiResult.vue'
import { Button } from '@/components/ui/button'
import { analyzeEvent } from '@/lib/eventAnalysis'

/** The AI analysis on the page of an event */
const props = defineProps<{ id: string, enabled: boolean, running: boolean, analysis?: EventAnalysis | null, count: number, reload: () => Promise<void> }>()
const pending = ref(false)
const busy = computed(() => pending.value || props.running)

async function analyze() {
  pending.value = true
  // Busy until the result is shown, so that it is not analyzed twice
  if (await analyzeEvent(props.id)) await props.reload()
  pending.value = false
}
const card = useTemplateRef('card')
/** Goes to the card, and starts the analysis if there is none yet */
function show() {
  const element: HTMLElement | undefined = card.value?.$el
  element?.scrollIntoView({ block: 'start' })
  element?.focus({ preventScroll: true })
  if (props.enabled && !props.analysis && !busy.value) analyze()
}
defineExpose({ busy, show })
// Started before this page was opened
useIntervalFn(() => props.running && !pending.value && props.reload(), 3000)
</script>

<template>
  <SectionCard ref="card" tabindex="-1" class="scroll-mt-18 outline-none" title="AI analysis" :description="analysis ? `${analysis.Model}, ${new Date(analysis.Time).toLocaleString()}` : undefined">
    <template v-if="enabled" #action>
      <Button size="sm" :variant="analysis ? 'outline' : 'default'" :disabled="busy" @click="analyze"><SparklesIcon data-icon="inline-start" /> {{ analysis ? 'Analyze again' : 'Analyze with AI' }}</Button>
    </template>
    <AiResult :enabled="enabled" :running="busy" :analysis="analysis" :count="count" />
  </SectionCard>
</template>
