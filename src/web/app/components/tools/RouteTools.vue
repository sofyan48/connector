<script setup lang="ts">
import { reactive, ref, shallowRef } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

/** Ping, traceroute and whois */
const timeout = 5 * 60_000
const form = reactive({ target: '', hops: 64 as number | string })
const result = ref('')
const ping = () => run(async () => {
  result.value = ''
  const data = await api.get<Record<'ICMP' | 'TCP' | 'UDP', string[] | null>>('/api/tools/ping', { target: form.target.trim() }, timeout)
  result.value = (['ICMP', 'TCP', 'UDP'] as const).map(kind => `${kind} ping\n${(data[kind] ?? []).join('\n')}`).join('\n\n')
})
const trace = () => run(async () => {
  result.value = ''
  result.value = (await api.get<string[] | null>('/api/tools/traceroute', { target: form.target.trim(), maxhops: form.hops }, timeout) ?? []).join('\n')
})

const domain = ref('')
const whois = shallowRef<[string, string][]>()
function show(key: string, value: unknown) {
  if (key.endsWith('Date') && typeof value === 'string' && !Number.isNaN(Date.parse(value))) return new Date(value).toLocaleString()
  if (Array.isArray(value)) return value.map(item => typeof item === 'object' ? JSON.stringify(item) : String(item)).join(', ')
  return typeof value === 'object' ? JSON.stringify(value) : String(value)
}
const lookup = () => run(async () => {
  whois.value = undefined
  const data = await api.get<Record<string, unknown>>('/api/tools/whois', { target: domain.value.trim() }, timeout)
  whois.value = Object.entries(data).map(([key, value]) => [key, show(key, value)])
})
</script>

<template>
  <Columns>
    <SectionCard title="Ping and traceroute" description="Reach a server and show the network nodes on the way">
      <div class="grid gap-4 @sm:grid-cols-[1fr_8rem]">
        <TextField v-model="form.target" label="Domain or IP address" placeholder="1.1.1.1" />
        <TextField v-model="form.hops" type="number" min="1" label="Max hops" />
      </div>
      <pre v-if="result" class="ink max-h-96 overflow-auto rounded-2xl px-5 py-4 font-mono text-[0.8125rem]/6">{{ result }}</pre>
      <template #footer>
        <ActionButton :disabled="!form.target.trim()" :action="ping">Ping</ActionButton>
        <ActionButton variant="outline" :disabled="!form.target.trim()" :action="trace">Trace route</ActionButton>
      </template>
    </SectionCard>

    <SectionCard title="Whois" description="Owner and registration of a domain or IP address">
      <TextField v-model="domain" label="Domain or IP address" placeholder="example.com" />
      <dl v-if="whois" class="divide-y text-sm">
        <div v-for="[key, value] in whois" :key="key" class="grid gap-1 py-2 @lg:grid-cols-[12rem_1fr]">
          <dt class="font-medium">{{ key }}</dt><dd class="text-muted-foreground min-w-0 break-words whitespace-pre-line">{{ value }}</dd>
        </div>
      </dl>
      <template #footer><ActionButton :disabled="!domain.trim()" :action="lookup">Look up</ActionButton></template>
    </SectionCard>
  </Columns>
</template>
