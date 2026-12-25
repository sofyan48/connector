<script setup lang="ts">
import { computed } from 'vue'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { webLink } from '@/lib/network'
import type { PluginSpec } from '@/lib/plugins'
import { pluginType, pluginVersion } from '@/lib/plugins'

/** What a plugin says about itself, with more rows from the parent */
const props = defineProps<{ spec: PluginSpec, extra?: [string, string][] }>()
const open = defineModel<boolean>('open', { required: true })

const rows = computed(() => {
  const spec = props.spec
  return ([
    ['ID', spec.id],
    ['Author', spec.author],
    ['Contact', spec.author_contact],
    ['Version', pluginVersion(spec)],
    ['Type', pluginType(spec)],
    ['Website', spec.url],
    ...(props.extra ?? []),
  ] as [string, string][]).filter(([, value]) => value)
})
const paths = computed(() => {
  const spec = props.spec
  return ([
    ['Static capture paths', (spec.static_capture_paths ?? []).map(path => path.capture_path).join('\n')],
    ['Static capture ingress', spec.static_capture_ingress],
    ['Dynamic capture sniffing', spec.dynamic_capture_sniff],
    ['Dynamic capture ingress', spec.dynamic_capture_ingress],
    ['UI path', spec.ui_path],
    ['Event path', spec.subscription_path],
  ] as [string, string][]).map(([label, value]) => [label, value || 'Not registered'])
})
const endpoints = computed(() => props.spec.permitted_api_endpoints ?? [])
const events = computed(() => Object.entries(props.spec.subscriptions_events ?? {}))
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-2xl">
      <DialogHeader><DialogTitle>{{ spec.name }}</DialogTitle><DialogDescription>{{ spec.description }}</DialogDescription></DialogHeader>
      <dl class="divide-y text-sm">
        <div v-for="[label, value] in rows" :key="label" class="grid gap-1 py-2 sm:grid-cols-[11rem_1fr]">
          <dt class="font-medium">{{ label }}</dt>
          <dd class="min-w-0 break-words"><a v-if="webLink(value)" :href="webLink(value)" target="_blank" rel="noopener noreferrer" class="underline">{{ value }}</a><template v-else>{{ value }}</template></dd>
        </div>
      </dl>
      <section class="flex flex-col gap-1 text-sm">
        <h3 class="font-medium">Permitted API endpoints</h3>
        <p v-if="!endpoints.length" class="text-muted-foreground">None</p>
        <p v-for="endpoint in endpoints" :key="endpoint.method + endpoint.endpoint" class="break-words"><code>{{ endpoint.method }} {{ endpoint.endpoint }}</code><span class="text-muted-foreground"> {{ endpoint.reason }}</span></p>
        <p v-if="endpoints.length" class="text-muted-foreground">The plugin uses these with an API key that Connector creates when the plugin starts.</p>
      </section>
      <section class="flex flex-col gap-1 text-sm">
        <h3 class="font-medium">Subscribed events</h3>
        <p v-if="!events.length" class="text-muted-foreground">None</p>
        <p v-for="[event, comment] in events" :key="event" class="break-words"><code>{{ event }}</code><span class="text-muted-foreground"> {{ comment }}</span></p>
      </section>
      <section class="text-sm">
        <h3 class="font-medium">Registered paths</h3>
        <p class="text-muted-foreground">Requests to static capture paths go to the plugin. With dynamic capture, the plugin sees the headers of every request and may take it over.</p>
        <dl class="divide-y">
          <div v-for="[label, value] in paths" :key="label" class="grid gap-1 py-2 sm:grid-cols-[11rem_1fr]"><dt class="font-medium">{{ label }}</dt><dd class="min-w-0 break-words whitespace-pre-line">{{ value }}</dd></div>
        </dl>
      </section>
    </DialogContent>
  </Dialog>
</template>
