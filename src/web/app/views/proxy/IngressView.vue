<script setup lang="ts">
import { CloudIcon, GlobeIcon, LogInIcon } from '@lucide/vue'
import { computed, reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import DataTable from '@/components/common/DataTable.vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePolling } from '@/composables/usePolling'
import { useResource } from '@/composables/useResource'
import { useSetting } from '@/composables/useSetting'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

// Cutting off the proxy would cut off this panel as well when it is opened through the proxy
const { data: proxied } = useResource(() => api.get<boolean>('/api/proxy/requestIsProxied'))

const port = ref<number | string>('')
const savedPort = ref(0)
const { error, reload: reloadPort } = useResource(async () => {
  savedPort.value = (await api.get<{ Option: { Port: number } }>('/api/proxy/status')).Option.Port
  port.value = savedPort.value
  return true
})
async function savePort() {
  await run(async () => {
    const value = Number(port.value)
    if (!Number.isInteger(value) || value < 1 || value > 65535) throw new Error('Enter a port from 1 to 65535')
    await api.post('/api/proxy/setIncoming', { incoming: value })
    await reloadPort()
  }, 'Listening port updated')
}

const tls = useSetting('/api/cert/tls', 'set', false)
async function setTls(enable?: boolean) {
  if (!await tls.set(!!enable)) return
  const [from, to] = enable ? [80, 443] : [443, 80]
  if (savedPort.value !== from) return
  if (await confirm({ title: `Change the listening port to ${to}?`, description: `Browsers use port ${to} for ${enable ? 'HTTPS' : 'HTTP'} unless the address says otherwise.`, action: 'Change port', destructive: false })) {
    port.value = to
    await savePort()
  }
}

const { data: port80, reload: reloadPort80 } = useResource(() => api.get<{ config: boolean, runtime: boolean }>('/api/proxy/listenPort80'))
async function setPort80(enable?: boolean) {
  await run(() => api.post('/api/proxy/listenPort80', { enable: !!enable }), enable ? 'HTTP server enabled' : 'HTTP server disabled')
  await reloadPort80()
}
const { value: redirect } = useSetting('/api/proxy/useHttpsRedirect', 'set', false)

const versions = [
  { value: '1.0', label: 'TLS 1.0', hint: 'Deprecated, only for very old clients.' },
  { value: '1.1', label: 'TLS 1.1', hint: 'Deprecated, only for very old clients.' },
  { value: '1.2', label: 'TLS 1.2', hint: 'Recommended. Supported by all modern browsers.' },
  { value: '1.3', label: 'TLS 1.3', hint: 'Strictest. Rejects clients without TLS 1.3.' },
]
const { value: version, set: setVersion } = useSetting('/api/cert/tlsMinVersion', 'set', '1.2')
const { value: profile, set: saveProfile } = useSetting('/api/cert/tlsCipherProfile', 'set', 'default')
const versionHint = computed(() => versions.find(v => v.value === version.value)?.hint)
async function setProfile(value?: string) {
  const required = { intermediate: '1.2', modern: '1.3' }[value ?? '']
  if (required && version.value < required && !await setVersion(required)) return
  await saveProfile(value ?? 'default')
}

const quic = ref(false)
const proxyProtocol = ref(false)
const development = ref(false)
const { reload: reloadProtocols } = useResource(async () => {
  [quic.value, proxyProtocol.value, development.value] = await Promise.all([
    api.get<boolean>('/api/proxy/quic'),
    api.get<boolean>('/api/proxy/proxyProtocol'),
    api.get<boolean>('/api/proxy/developmentMode'),
  ])
})
async function setProtocol(action: () => Promise<unknown>) {
  await run(action, 'Setting updated')
  // Enabling one of the protocols turns off the other
  await reloadProtocols()
}

const timeouts = reactive({ readHeaderTimeout: 0 as number | string, writeTimeout: 0 as number | string, idleTimeout: 0 as number | string })
useResource(async () => Object.assign(timeouts, await api.get<typeof timeouts>('/api/proxy/timeouts')))
async function saveTimeouts() {
  await run(async () => {
    if (Object.values(timeouts).some(value => value === '' || !Number.isInteger(Number(value)) || Number(value) < 0)) throw new Error('Enter whole numbers from 0')
    await api.post('/api/proxy/timeouts', timeouts)
  }, 'Timeouts updated')
}

const { data: listeners, error: listenersError } = usePolling<{ address: string, domains: string[] | null }[] | null>('/api/proxy/listeningPorts/list', 10_000)

const flow = computed(() => [
  { icon: CloudIcon, title: 'Internet', note: tls.value.value ? port80.value?.config ? 'HTTP and HTTPS' : 'HTTPS' : 'HTTP' },
  { icon: LogInIcon, title: 'Listening port', note: `${savedPort.value || '–'}${tls.value.value ? ', TLS' : ''}`, active: true },
  { icon: GlobeIcon, title: 'Your hosts', note: 'matched by domain' },
])
const flowLabel = computed(() => {
  if (!tls.value.value || !port80.value?.config) return `Visitors connect to port ${savedPort.value || '–'}`
  return redirect.value ? `Port 80 redirects to HTTPS on port ${savedPort.value}` : `Port 80 also serves plain HTTP, port ${savedPort.value} serves HTTPS`
})
</script>

<template>
  <PageHeader title="Ingress" description="How the reverse proxy accepts connections." />
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Notice v-if="proxied" kind="warning" title="This panel is opened through the proxy">
    Some settings are disabled, so that you do not lose access to this panel by accident.
  </Notice>

  <FlowStrip :label="flowLabel" :nodes="flow" />

  <div class="grid gap-5 *:min-w-0 lg:grid-cols-2 2xl:grid-cols-3">
    <SectionCard title="Listening port">
      <TextField v-model="port" type="number" min="1" max="65535" label="Port" class="max-w-40 font-mono" :disabled="proxied" />
      <SwitchField :model-value="tls.value.value" label="Use TLS (HTTPS)" description="Serve the hosts over HTTPS" :disabled="proxied" @update:model-value="setTls" />
      <template v-if="tls.value.value">
        <SwitchField :model-value="port80?.config" label="HTTP server on port 80" description="Also accept plain HTTP requests" :disabled="proxied" @update:model-value="setPort80" />
        <Notice v-if="port80?.config && !port80.runtime" kind="warning">
          Port 80 is used by another program, so the HTTP server may not work.
        </Notice>
        <SwitchField v-model="redirect" :disabled="proxied || !port80?.config" label="Redirect HTTP to HTTPS" description="Needs the HTTP server on port 80" />
      </template>
      <template #footer>
        <ActionButton :disabled="proxied || Number(port) === savedPort" :action="savePort">Apply port</ActionButton>
      </template>
    </SectionCard>

    <SectionCard title="TLS">
      <SelectField v-model="version" label="Minimum version" :options="versions" :description="versionHint" />
      <SelectField
        :model-value="profile"
        label="Cipher profile"
        :options="[{ value: 'default', label: 'Default (Go)' }, { value: 'intermediate', label: 'Intermediate (Mozilla)' }, { value: 'modern', label: 'Modern (Mozilla)' }]"
        description="Intermediate and Modern remove old CBC ciphers that SSL scanners report. Modern requires TLS 1.3."
        @update:model-value="setProfile"
      />
    </SectionCard>

    <SectionCard title="Protocols" class="lg:max-2xl:col-span-2" description="PROXY protocol and HTTP/3 cannot be used together. Enabling one turns off the other.">
      <SwitchField :model-value="proxyProtocol" label="PROXY protocol" description="Accept v1 and v2 headers on the TLS listener" :disabled="proxied" @update:model-value="on => setProtocol(() => api.get('/api/proxy/proxyProtocol', { enable: !!on }))" />
      <SwitchField :model-value="quic" label="HTTP/3 (QUIC)" description="Serve HTTP/3 over UDP on the same port" :disabled="proxied" @update:model-value="on => setProtocol(() => api.post('/api/proxy/quic', { enable: !!on }))" />
      <SwitchField :model-value="development" label="Development mode" description="Tell browsers not to cache anything. Turn off in production." @update:model-value="on => setProtocol(() => api.get('/api/proxy/developmentMode', { enable: !!on }))" />
    </SectionCard>
  </div>

  <SectionCard title="Timeouts" description="In seconds, 0 disables the timeout. Saving restarts the proxy if it is running.">
    <div class="grid items-start gap-5 @2xl:grid-cols-3">
      <TextField v-model="timeouts.readHeaderTimeout" type="number" min="0" label="Read headers" description="Time a client has to send its request headers. Limits Slowloris attacks." />
      <TextField v-model="timeouts.writeTimeout" type="number" min="0" label="Write" description="Time to send a full response. Keep 0 for large downloads and streaming." />
      <TextField v-model="timeouts.idleTimeout" type="number" min="0" label="Idle" description="How long an unused keep-alive connection stays open" />
    </div>
    <template #footer>
      <ActionButton :disabled="proxied" :action="saveTimeouts">Save timeouts</ActionButton>
    </template>
  </SectionCard>

  <SectionCard title="Secondary listening ports" description="Extra ports that hosts listen on. Set them in the General tab of a host.">
    <DataTable :columns="['Address', 'Hosts']" :rows="listeners === undefined ? undefined : listeners ?? []" :error="listenersError" empty="No secondary port">
      <template #default="{ row }">
        <TableCell class="font-mono font-medium">{{ row.address }}</TableCell>
        <TableCell>
          <div class="flex flex-wrap gap-1">
            <Badge v-for="domain in row.domains" :key="domain" variant="secondary">{{ domain }}</Badge>
          </div>
        </TableCell>
      </template>
    </DataTable>
  </SectionCard>
</template>
