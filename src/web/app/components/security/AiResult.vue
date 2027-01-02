<script setup lang="ts">
import type { EventAnalysis } from '@/lib/securityEvents'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { outcomes, verdicts } from '@/lib/securityEvents'

/** What a language model says about an event. Its texts are shown as plain text, as the client can influence them */
defineProps<{ enabled: boolean, running: boolean, analysis?: EventAnalysis | null, count: number }>()
</script>

<template>
  <div class="@container flex min-w-0 flex-col gap-5">
    <p v-if="running" class="text-muted-foreground flex items-center gap-2.5" aria-live="polite"><Spinner class="size-4.5 shrink-0" /> The model judges this event. This can take a few minutes, and continues if you leave the page.</p>
    <template v-else-if="!enabled && !analysis">
      <p class="text-muted-foreground">A language model can judge what the client tried, if it may have worked, and what to do next. Set up OpenAI or a compatible server first.</p>
      <Button as-child size="sm" class="self-start"><RouterLink to="/ai-analysis">Open settings</RouterLink></Button>
    </template>
    <p v-else-if="!analysis" class="text-muted-foreground">Not analyzed yet. The event is sent to your AI server, to judge what the client tried, if it may have worked, and what to do next.</p>
    <template v-if="analysis">
      <div class="flex flex-col items-start gap-2.5">
        <div class="flex flex-wrap gap-1.5">
          <StatusBadge :variant="verdicts[analysis.Verdict]?.variant ?? 'secondary'">{{ verdicts[analysis.Verdict]?.label ?? analysis.Verdict }}</StatusBadge>
          <Badge variant="secondary">{{ outcomes[analysis.Outcome] ?? analysis.Outcome }}</Badge>
        </div>
        <p class="wrap-anywhere">{{ analysis.Summary }}</p>
      </div>
      <div v-if="analysis.Evidence?.length || analysis.Steps?.length" class="grid gap-5 @2xl:grid-cols-2">
        <div v-if="analysis.Evidence?.length" class="flex flex-col gap-2">
          <h3 class="font-semibold">Evidence</h3>
          <ul class="list-disc space-y-1.5 pl-5"><li v-for="(text, position) in analysis.Evidence" :key="position" class="wrap-anywhere">{{ text }}</li></ul>
        </div>
        <div v-if="analysis.Steps?.length" class="flex flex-col gap-2">
          <h3 class="font-semibold">What to do</h3>
          <ol class="list-decimal space-y-1.5 pl-5"><li v-for="(text, position) in analysis.Steps" :key="position" class="wrap-anywhere">{{ text }}</li></ol>
        </div>
      </div>
      <p class="text-muted-foreground text-[0.8125rem]">
        <template v-if="count > analysis.Count">{{ (count - analysis.Count).toLocaleString() }} more requests followed since then. </template>AI can be wrong, and the text of an attacker can influence it. Check before you act.
      </p>
    </template>
  </div>
</template>
