<script setup lang="ts">
import { FolderIcon, GlobeIcon, HardDriveIcon } from '@lucide/vue'
import { reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import InkPanel from '@/components/common/InkPanel.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import type { Params } from '@/lib/api'
import { api } from '@/lib/api'
import { useIngressStore } from '@/stores/ingress'

interface Status {
  ListeningPort: number
  EnableDirectoryListing: boolean
  WebRoot: string
  Running: boolean
  DisableListenToAllInterface: boolean
  EnableWebDAV: boolean
  WebDAVPort: number
  WebDAVRunning: boolean
  UseCustomCredentials: boolean
  CustomCredentialsUsername: string
}
const ingress = useIngressStore()
const form = reactive({ port: '' as number | string, davPort: '' as number | string, username: '', password: '' })
const { data, error, reload } = useResource(async () => {
  const status = await api.get<Status>('/api/webserv/status')
  Object.assign(form, { port: status.ListeningPort, davPort: status.WebDAVPort, username: status.CustomCredentialsUsername, password: '' })
  return status
})
/** Change something, then show the state that Connector reports */
async function change(path: string, params: Params, success: string) {
  await run(() => api.post(`/api/webserv/${path}`, params), success)
  await reload()
}
const toggle = (on: boolean | undefined) => change(on ? 'start' : 'stop', {}, on ? 'Static web server started' : 'Static web server stopped')
const toggleDav = (on: boolean | undefined) => change(on ? 'webdav/start' : 'webdav/stop', {}, on ? 'WebDAV server started' : 'WebDAV server stopped')
async function savePort() {
  await ingress.loadStatus()
  if (ingress.port === Number(form.port) && !await confirm({ title: 'Use the port of the proxy?', description: `The proxy already listens on port ${form.port}, so one of them may not start.`, action: 'Use this port' })) return
  await change('setPort', { port: form.port }, 'Port updated')
}
async function saveCredentials() {
  if (form.username.length < 3 || form.username.length > 32) return run(async () => { throw new Error('The username needs 3 to 32 characters') })
  if (form.password.length < 8) return run(async () => { throw new Error('The password needs at least 8 characters') })
  await change('webdav/setCustomCredentials', { username: form.username, password: form.password }, 'Credentials updated')
}
const clients = [
  ['Windows', 'Use WinSCP, or map this network drive in File Explorer.', '\\\\webdav.example.com@SSL\\'],
  ['macOS', 'Press Cmd + K in Finder and enter this address.', 'https://webdav.example.com'],
  ['Linux', 'Connect with your file manager, or run this command.', 'mount -t davfs https://webdav.example.com /mnt/webdav'],
]
</script>

<template>
  <PageHeader title="Static web server" description="Serves HTML, CSS and other files from a folder of this server" />
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <template v-if="data">
    <FlowStrip
      label="How a file reaches a visitor"
      :nodes="[
        { icon: GlobeIcon, title: 'Host or Default Site', note: 'with this server as target' },
        { icon: HardDriveIcon, title: 'Static web server', note: data.Running ? `127.0.0.1:${data.ListeningPort}` : 'stopped', active: true },
        { icon: FolderIcon, title: 'Document root', note: `${data.WebRoot}/html/` },
      ]"
    />
    <div class="grid gap-5 *:min-w-0 xl:grid-cols-2">
      <SectionCard title="Web server">
        <template #action><StatusBadge :variant="data.Running ? 'success' : 'secondary'">{{ data.Running ? `Running on port ${data.ListeningPort}` : 'Stopped' }}</StatusBadge></template>
        <SwitchField :model-value="data.Running" label="Enable the static web server" @update:model-value="toggle" />
        <SwitchField :model-value="data.EnableDirectoryListing" label="Directory listing" description="List the files of folders without an index file" @update:model-value="on => change('setDirList', { enable: on }, 'Directory listing updated')" />
        <SwitchField :model-value="!data.DisableListenToAllInterface" label="Listen on all interfaces" description="When off, only this server and your proxy hosts can reach it" @update:model-value="on => change('disableListenAllInterface', { disable: !on }, 'Interfaces updated')" />
        <TextField :model-value="`${data.WebRoot}/html/`" label="Document root" readonly description="Only changes with the -webserv startup flag of Connector, for security" />
        <TextField v-model="form.port" type="number" min="1" max="65535" label="Port">Use <code>http://127.0.0.1:{{ data.ListeningPort }}</code> as target of a host to publish it. Opening the port to the internet is not recommended.</TextField>
        <template #footer><ActionButton :action="savePort">Save port</ActionButton></template>
      </SectionCard>
      <SectionCard title="WebDAV" description="Manage the files of the web server with a WebDAV client. Only listens on 127.0.0.1.">
        <template #action><StatusBadge :variant="data.WebDAVRunning ? 'success' : 'secondary'">{{ data.WebDAVRunning ? `Running on port ${data.WebDAVPort}` : 'Stopped' }}</StatusBadge></template>
        <SwitchField :model-value="data.EnableWebDAV" label="Enable the WebDAV server" @update:model-value="toggleDav" />
        <TextField v-model="form.davPort" type="number" min="1" max="65535" label="Port" />
        <SwitchField :model-value="data.UseCustomCredentials" label="Custom credentials" description="Instead of the admin account of Connector" @update:model-value="on => change('webdav/setUseCustomCredentials', { enable: on }, on ? 'Custom credentials enabled. Set the username and password now.' : 'WebDAV uses the admin account')" />
        <template v-if="data.UseCustomCredentials">
          <TextField v-model="form.username" label="Username" maxlength="32" autocomplete="off" />
          <TextField v-model="form.password" type="password" label="New password" placeholder="At least 8 characters" autocomplete="new-password" />
          <div><ActionButton variant="outline" :action="saveCredentials">Save credentials</ActionButton></div>
        </template>
        <template #footer><ActionButton :action="() => change('webdav/setPort', { port: form.davPort }, 'WebDAV port updated')">Save port</ActionButton></template>
      </SectionCard>
    </div>
    <InkPanel title="Connect to WebDAV" description="The server shares the whole www folder: html has your files, templates has the pages of Connector.">
      <p>
        First <RouterLink class="text-primary underline underline-offset-4" :to="{ path: '/hosts/new', query: { target: `127.0.0.1:${data.WebDAVPort}` } }">add a host</RouterLink>, such as webdav.example.com, with the target 127.0.0.1:{{ data.WebDAVPort }}. Use HTTPS, as clients send the password. Then log in with {{ data.UseCustomCredentials ? 'the custom credentials' : 'your Connector admin account' }}.
      </p>
      <dl class="grid gap-3.5 @3xl:grid-cols-3">
        <div v-for="[system, text, address] in clients" :key="system" class="bg-card flex flex-col gap-2 rounded-xl border p-4.5">
          <dt class="text-[0.9375rem] font-semibold">{{ system }}</dt>
          <dd class="text-muted-foreground">{{ text }}</dd>
          <dd class="text-primary font-mono text-[0.8125rem] wrap-anywhere">{{ address }}</dd>
        </div>
      </dl>
    </InkPanel>
  </template>
</template>
