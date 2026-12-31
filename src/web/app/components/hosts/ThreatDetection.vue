<script setup lang="ts">
import { computed, reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { splitList } from '@/lib/proxy'

/** Threat detection of a host, / is the default site. It has its own Save button. */
const props = defineProps<{ host: string }>()

interface Config { Mode: string, ExcludedPaths: string[], ExcludedRules: string[], BanAttackers: boolean }
const form = reactive({ enabled: false, ban: false, paths: '', rules: '' })
const { data, error, reload } = useResource(async () => {
  const config = await api.get<Config>('/api/proxy/threatdetect/get', { ep: props.host })
  Object.assign(form, { enabled: config.Mode === 'preview', ban: config.BanAttackers, paths: config.ExcludedPaths.join('\n'), rules: config.ExcludedRules.join(', ') })
  return config
})

const { data: scan } = useResource(() => api.get<{ Settings: { Enabled: boolean, Preview: boolean } }>('/api/scanprotect/get'))
const scanIsOn = computed(() => scan.value?.Settings.Enabled && !scan.value.Settings.Preview)

// What is in effect now, the switch only changes it once it is saved
const active = computed(() => data.value?.Mode === 'preview')

async function save() {
  const config: Config = {
    Mode: form.enabled ? 'preview' : '',
    BanAttackers: form.ban,
    ExcludedPaths: splitList(form.paths, '\n'),
    ExcludedRules: splitList(form.rules, /[\s,]+/),
  }
  if (await run(() => api.post('/api/proxy/threatdetect/set', { ep: props.host, config: JSON.stringify(config) }), form.enabled ? 'Threat detection is on' : 'Threat detection is off')) await reload()
}
</script>

<template>
  <SectionCard title="Threat detection" description="Looks for attacks in requests that passed the other checks, and for leaked data in responses.">
    <template v-if="data" #action><Badge :variant="active ? 'success' : 'secondary'">{{ active ? 'On' : 'Off' }}</Badge></template>
    <Notice v-if="error" kind="error">{{ error }}</Notice>
    <template v-else>
      <SwitchField v-model="form.enabled" :disabled="!data" label="Detect threats">
        Does not block the requests. Findings are listed in <RouterLink to="/security-events">Security Events</RouterLink>.
      </SwitchField>
      <template v-if="form.enabled">
        <SwitchField v-model="form.ban" label="Ban attackers" description="Bans a client on all hosts after a clear attack: remote command execution, PHP or SQL injection, file inclusion or a Java attack that at least two rules match, Log4Shell, or a script for the Jenkins console that reads secrets. The first request still reaches the upstream. Leave it off if users post commands or code here, or exclude those paths." />
        <Notice v-if="form.ban && scan && !scanIsOn" kind="warning">
          Nobody is banned yet, as Scan Protection is {{ scan.Settings.Enabled ? 'in preview' : 'off' }}. Change it under <RouterLink to="/scan-protection">Scan Protection</RouterLink>.
        </Notice>
      </template>
      <div v-if="form.enabled" class="grid items-start gap-5 @2xl:grid-cols-2">
        <TextField v-model="form.paths" multiline rows="3" spellcheck="false" class="font-mono" label="Excluded paths (optional)" :placeholder="'/uploads/\n/api/stream'" description="One path prefix per line. These requests and their responses are not inspected." />
        <TextField v-model="form.rules" multiline rows="3" spellcheck="false" class="font-mono" label="Excluded rules (optional)" placeholder="942100, payment-card" description="IDs from the security events, separated by commas. Use this for false positives." />
      </div>
      <p class="text-muted-foreground text-sm">Checks the first 8 KB of a request body and 64 KB of a response. WebSocket messages and responses compressed with Brotli or zstd are not checked.</p>
    </template>
    <template #footer>
      <ActionButton :disabled="!data" :action="save">Save threat detection</ActionButton>
      <p v-if="data && form.enabled !== active" class="text-muted-foreground text-sm">Not saved yet, it is still {{ active ? 'on' : 'off' }}</p>
    </template>
  </SectionCard>
</template>
