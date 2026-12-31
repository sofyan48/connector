<script setup lang="ts">
import type { EventSample } from '@/lib/securityEvents'
import { computed } from 'vue'
import { markText } from '@/lib/securityEvents'

/** A request as it was received, with the parts that a rule matched marked */
const props = defineProps<{ sample: EventSample, host: string, marks: string[] }>()

const body = computed(() => {
  const text = props.sample.Request?.Body ?? ''
  try {
    return JSON.stringify(JSON.parse(text), null, 2)
  }
  catch {
    // Not JSON, or cut off
    return text
  }
})
const sections = computed(() => {
  const { Method, Path, Request } = props.sample
  return [
    { title: '', lines: [{ name: Method, value: `${Path}${Request?.Query ? `?${Request.Query}` : ''}` }] },
    { title: 'Headers', lines: [{ name: 'Host', value: props.host }, ...(Request?.Headers ?? []).map(header => ({ name: header.Name, value: header.Value }))] },
    { title: 'Body', lines: body.value ? [{ name: '', value: body.value }] : [] },
  ].filter(section => section.lines.length)
})
</script>

<template>
  <div class="bg-muted flex flex-col gap-4 rounded-xl p-4 font-mono text-[0.8125rem] leading-relaxed">
    <div v-for="section in sections" :key="section.title" class="flex flex-col gap-1" :class="{ 'border-t pt-4': section.title }">
      <p v-if="section.title" class="text-muted-foreground mb-1 font-sans text-xs font-medium">{{ section.title }}</p>
      <p v-for="(line, index) in section.lines" :key="index" class="wrap-anywhere whitespace-pre-wrap" :class="{ 'text-sm font-semibold': !section.title }"><span v-if="line.name" :class="section.title ? 'text-muted-foreground' : 'text-primary'">{{ line.name }}{{ section.title ? ': ' : ' ' }}</span><template v-for="(part, position) in markText(line.value, marks)" :key="position"><mark v-if="part.marked" class="bg-destructive-soft text-destructive rounded-sm px-0.5 font-semibold">{{ part.text }}</mark><template v-else>{{ part.text }}</template></template></p>
    </div>
  </div>
</template>
