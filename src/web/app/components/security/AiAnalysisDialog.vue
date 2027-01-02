<script setup lang="ts">
import type { EventAnalysis, SecurityEvent } from '@/lib/securityEvents'
import { SparklesIcon } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import AiResult from '@/components/security/AiResult.vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'

/** The AI analysis of an event in the list. It is open while there is an event */
const event = defineModel<SecurityEvent>()
defineProps<{ enabled: boolean, running: boolean, analysis?: EventAnalysis }>()
defineEmits<{ analyze: [] }>()
const open = computed({ get: () => !!event.value, set: value => !value && (event.value = undefined) })
/** Kept while the dialog fades out */
const shown = ref<SecurityEvent>()
watch(event, value => value && (shown.value = value), { immediate: true })
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent v-if="shown" class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>AI analysis: {{ shown.Rule }}</DialogTitle>
        <DialogDescription class="wrap-anywhere">{{ shown.IP }} on {{ shown.Host || '(no host)' }}<template v-if="analysis">, {{ analysis.Model }}, {{ new Date(analysis.Time).toLocaleString() }}</template></DialogDescription>
      </DialogHeader>
      <AiResult :enabled="enabled" :running="running" :analysis="analysis" :count="shown.Count" />
      <DialogFooter>
        <Button variant="outline" as-child><RouterLink :to="`/security-events/${shown.ID}`">Details of the event</RouterLink></Button>
        <Button v-if="enabled" :variant="analysis ? 'outline' : 'default'" :disabled="running" @click="$emit('analyze')"><SparklesIcon data-icon="inline-start" /> {{ analysis ? 'Analyze again' : 'Analyze with AI' }}</Button>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
