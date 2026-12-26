<script setup lang="ts">
import { PencilIcon } from '@lucide/vue'
import { computed, ref } from 'vue'
import Columns from '@/components/common/Columns.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Button } from '@/components/ui/button'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { HostForm, ProxyHost } from '@/lib/proxy'
import { splitList } from '@/lib/proxy'
import { tagHues } from '@/lib/tags'
import ValueList from './ValueList.vue'

const props = defineProps<{ host: ProxyHost, allTags: string[] }>()
const emit = defineEmits<{ changed: [], renamed: [name: string] }>()
const form = defineModel<HostForm>('form', { required: true })
const hues = computed(() => tagHues([...props.allTags, ...props.host.Tags ?? []]))

const renameOpen = ref(false)
const newName = ref('')
function rename() {
  newName.value = props.host.RootOrMatchingDomain
  renameOpen.value = true
}
async function submitName() {
  const name = newName.value.trim()
  if (name === props.host.RootOrMatchingDomain) return true
  const done = await run(() => api.post('/api/proxy/setHostname', { oldHostname: props.host.RootOrMatchingDomain, newHostname: name }), 'Hostname changed')
  if (done) emit('renamed', name)
  return done
}

async function save(action: () => Promise<unknown>, message: string) {
  const done = await run(action, message)
  if (done) emit('changed')
  return done
}
const setAliases = (alias: string[]) => save(() => api.post('/api/proxy/setAlias', { ep: props.host.RootOrMatchingDomain, alias: JSON.stringify(alias) }), 'Aliases updated')
const setTags = (tags: string[]) => save(() => api.post('/api/proxy/setTags', { rootname: props.host.RootOrMatchingDomain, tags: tags.join(',') }), 'Tags updated')
const setPorts = (ports: string[]) => save(async () => {
  if (ports.some(port => !port.includes(':'))) throw new Error('Write the port as :8080 or 192.168.1.1:8080')
  await api.post('/api/proxy/listeningPorts/set', { domain: props.host.RootOrMatchingDomain, ports: JSON.stringify(ports) })
}, 'Listening ports updated')
</script>

<template>
  <Columns>
    <SectionCard title="Hostname" description="Requests to these names are handled by this host.">
      <div class="flex items-center gap-2">
        <span class="min-w-0 font-medium break-all">{{ host.RootOrMatchingDomain }}</span>
        <Button variant="outline" size="sm" @click="rename">
          <PencilIcon data-icon="inline-start" /> Rename
        </Button>
      </div>
      <ValueList label="Aliases" :values="host.MatchingDomainAlias ?? []" placeholder="alias.mydomain.com" description="Wildcards such as *.mydomain.com are allowed." :save="setAliases" />
      <ValueList label="Tags" :values="host.Tags ?? []" :suggestions="allTags" :hues="hues" placeholder="mediaserver" description="Used to filter the list of hosts." :parse="splitList" :save="setTags" />
      <ValueList label="Alternative listening ports" :values="host.ListeningPorts ?? []" placeholder=":8080 or 192.168.1.1:8080" description="Ports this host also listens on, next to the main port." :save="setPorts" />
    </SectionCard>

    <SectionCard title="Connections">
      <SwitchField v-model="form.bpgtls" label="Allow plain HTTP" description="Accept connections without TLS" />
      <SwitchField v-model="form.enableConnectSupport" label="HTTP CONNECT tunneling" description="Allow CONNECT to the upstream of this host only. Leave off unless you need forward-proxy tunneling." />
      <SwitchField v-model="form.enableUpgradeForwarding" label="Forward protocol upgrades" description="Send Upgrade requests other than WebSocket, such as Tailscale and Headscale TS2021, to the upstream as a raw tunnel" />
    </SectionCard>
  </Columns>

  <SectionCard title="Logging and statistics">
    <div class="grid items-start gap-5 @2xl:grid-cols-2">
      <div class="flex flex-col gap-5">
        <SwitchField v-model="form.dLogging" label="Disable request logging" />
        <SwitchField v-model="form.dErrorLogging" :disabled="form.dLogging" label="Skip failed requests in the log" description="Requests rejected or failed by Connector, such as by access rules, rate limit or login" />
        <SwitchField v-model="form.dSuccLogging" :disabled="form.dLogging" label="Skip successful requests in the log" description="Requests served by the upstream" />
      </div>
      <div class="flex flex-col gap-5">
        <SwitchField v-model="form.dStatisticCollection" label="Disable statistics" description="Requests can still be logged" />
        <SwitchField v-model="form.dErrorStatistic" :disabled="form.dStatisticCollection" label="Skip failed requests in statistics" description="Also leaves them out of the traffic map" />
        <SwitchField v-model="form.dSuccStatistic" :disabled="form.dStatisticCollection" label="Skip successful requests in statistics" description="Also leaves them out of the traffic map" />
      </div>
    </div>
  </SectionCard>

  <FormDialog v-model:open="renameOpen" title="Rename host" :submit="submitName">
    <TextField v-model="newName" label="Hostname" required placeholder="new.example.com" />
  </FormDialog>
</template>
