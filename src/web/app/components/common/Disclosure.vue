<script setup lang="ts">
import { ChevronRightIcon } from '@lucide/vue'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'

/** A title that shows or hides the content below it */
defineProps<{ title: string }>()
const open = defineModel<boolean>('open', { default: false })
</script>

<template>
  <Collapsible v-model:open="open">
    <CollapsibleTrigger class="flex w-full items-center gap-2 rounded-md py-1 text-left text-[0.9375rem] font-medium outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/50">
      <ChevronRightIcon class="text-muted-foreground size-4 shrink-0 transition-transform" :class="{ 'rotate-90': open }" />
      {{ title }}
    </CollapsibleTrigger>
    <CollapsibleContent>
      <slot />
    </CollapsibleContent>
  </Collapsible>
</template>
