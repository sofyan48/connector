<script setup lang="ts">
import { BotIcon, CopyIcon, DatabaseIcon, PlugIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import IconButton from '@/components/common/IconButton.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import StepItem from '@/components/common/StepItem.vue'
import StepList from '@/components/common/StepList.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import type { AccessToken } from '@/components/extensions/AccessTokens.vue'
import AccessTokens, { formatTime } from '@/components/extensions/AccessTokens.vue'
import McpHostDialog from '@/components/extensions/McpHostDialog.vue'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { copyText, run } from '@/lib/action'
import { api } from '@/lib/api'

interface Connection { ID: string, Username: string, Created: number, LastUsed: number, Expires: number, Ends: number }
interface McpState {
  Settings: { Enabled: boolean, Port: number, MaskClientIPs: boolean, OAuth: { Enabled: boolean, PublicURL: string, UserIDs: string[] | null } }
  Path: string
  Running: boolean
  Error: string
  Tokens: AccessToken[] | null
  Hosts: string[]
  ClientID: string
  AuthorizeURL: string
  Connections: Connection[] | null
}
const form = reactive({ enabled: false, mask: true, port: '' as number | string, oauth: false, publicURL: '', users: [] as string[] })
const { data, error, reload } = useResource(async () => {
  const state = await api.get<McpState>('/api/mcp/get')
  const { Enabled, Port, MaskClientIPs, OAuth } = state.Settings
  Object.assign(form, { enabled: Enabled, mask: MaskClientIPs, port: Port, oauth: OAuth.Enabled, publicURL: OAuth.PublicURL, users: [...OAuth.UserIDs ?? []] })
  return state
})
const { data: users } = useResource(async () => await api.get<{ id: string, username: string, enable2FA: boolean }[] | null>('/api/sso/zorxauth/users/list') ?? [])
const hostOpen = ref(false)
async function save() {
  const wasEnabled = data.value?.Settings.Enabled
  if (!await run(() => api.post('/api/mcp/set', { ...form, users: JSON.stringify(form.users) }), 'MCP settings updated')) return
  await reload()
  // The next step, unless there is a host already
  if (!wasEnabled && data.value?.Running && !data.value.Hosts.length) hostOpen.value = true
}
async function disconnect(connection: Connection) {
  if (!await confirm({ title: `Disconnect ${connection.Username}?`, description: 'The AI client has to sign in again.', action: 'Disconnect' })) return
  if (await run(() => api.post('/api/mcp/connection/revoke', { id: connection.ID }), 'Connection revoked')) reload()
}
const lifetimes = [{ value: '30', label: '30 days' }, { value: '90', label: '90 days' }, { value: '365', label: '1 year' }, { value: '0', label: 'No expiry' }]
</script>

<template>
  <PageHeader title="MCP" description="Lets an AI client, such as a custom connector of Claude, read proxy hosts, traffic, uptime and security events. It cannot change anything.">
    <template #badge><StatusBadge v-if="data" :variant="data.Running ? 'success' : data.Error ? 'destructive' : 'secondary'">{{ data.Running ? 'Running' : data.Error ? 'Not running' : 'Off' }}</StatusBadge></template>
  </PageHeader>
  <Notice v-if="error || data?.Error" kind="error">{{ error || data?.Error }}</Notice>
  <FlowStrip
    label="What the AI client can reach"
    :nodes="[
      { icon: BotIcon, title: 'AI client', note: form.oauth ? 'token or sign in' : 'with an access token' },
      { icon: PlugIcon, title: 'MCP endpoint', note: data ? data.Hosts[0] ? `${data.Hosts[0]}${data.Path}` : `127.0.0.1:${data.Settings.Port}` : '', active: true },
      { icon: DatabaseIcon, title: 'Connector data', note: 'read only' },
    ]"
  />
  <Columns>
    <SectionCard title="Settings">
      <SwitchField v-model="form.enabled" label="Enable the MCP endpoint" />
      <SwitchField v-model="form.mask" label="Mask client addresses" description="Only send the network of a visitor to the AI client, such as 203.0.113.0/24" />
      <TextField v-model="form.port" type="number" min="1" max="65535" label="Port" description="Only listens on 127.0.0.1" />
      <SwitchField v-model="form.oauth" label="Sign in with Connector Auth (OAuth)" description="Users connect the AI client by signing in and choose how long it stays connected. They need no access token. Existing tokens keep working." />
      <template v-if="form.oauth">
        <TextField v-model="form.publicURL" type="url" label="Public URL of the MCP endpoint" placeholder="https://mcp.example.com" />
        <div class="flex flex-col gap-3">
          <h3 class="text-sm font-medium">Users who may connect</h3>
          <p v-if="users && !users.length" class="text-muted-foreground text-sm">No users yet. <RouterLink class="underline" to="/sso">Create one in SSO / OAuth2</RouterLink></p>
          <SwitchField v-for="user in users" :key="user.id" :label="user.username" :description="user.enable2FA ? undefined : '2FA is off'" :model-value="form.users.includes(user.id)" @update:model-value="on => form.users = on ? [...form.users, user.id] : form.users.filter(id => id !== user.id)" />
        </div>
        <dl v-if="data" class="grid gap-x-4 gap-y-1 text-sm @md:grid-cols-[auto_1fr]">
          <dt class="font-medium">Client ID (only if Claude asks for it)</dt><dd class="break-all"><code>{{ data.ClientID }}</code></dd>
          <dt class="font-medium">Sign in page</dt><dd class="break-all">{{ data.AuthorizeURL || 'Not available. Enable the Connector Auth gateway and set its login address first.' }}</dd>
        </dl>
      </template>
      <template #footer><ActionButton :disabled="!data" :action="save">Save</ActionButton></template>
    </SectionCard>

    <SectionCard v-if="data" title="Connect Claude">
      <div v-if="data.Hosts.length" class="flex flex-col gap-2 text-sm">
        <h3 class="font-medium">Address of the endpoint</h3>
        <div v-for="host in data.Hosts" :key="host" class="flex items-center gap-2">
          <code class="min-w-0 break-all">https://{{ host }}{{ data.Path }}</code>
          <IconButton :icon="CopyIcon" label="Copy" @click="copyText(`https://${host}${data.Path}`)" />
        </div>
      </div>
      <div v-else class="flex flex-col items-start gap-3 text-sm">
        <p>The endpoint is only reachable on this machine. Claude needs a host with its own domain.</p>
        <Button variant="outline" size="sm" :disabled="!data.Running" @click="hostOpen = true">Save</Button>
      </div>
      <StepList class="[&_a]:underline [&_p]:text-muted-foreground [&_p]:-mt-1.5">
        <StepItem title="Serve it over HTTPS"><p>The domain needs a valid certificate and port 443. Leave SSO, basic auth and CAPTCHA off for its host, as the token protects it.</p></StepItem>
        <StepItem title="Limit who can reach it"><p>Recommended: give the host its own access rule that only allows the <a href="https://platform.claude.com/docs/en/api/ip-addresses" target="_blank" rel="noopener noreferrer">outbound addresses of Anthropic</a>. All users of Claude share them, so the token is still needed. Claude Code connects from your own address, so allow that too if you use it.</p></StepItem>
        <StepItem title="Add the connector in Claude">
          <p v-if="data.Settings.OAuth.Enabled">Add a custom connector with the URL <code>https://{{ data.Hosts[0] ?? 'mcp.example.com' }}{{ data.Path }}</code>, choose OAuth and sign in. No client ID, secret, access token or <code>Authorization</code> header is needed. After signing in, choose how long Claude stays connected.</p>
          <p v-if="data.Settings.OAuth.Enabled">For Claude Code, run <code class="break-all">claude mcp add --transport http connector https://{{ data.Hosts[0] ?? 'mcp.example.com' }}{{ data.Path }}</code>, then enter <code>/mcp</code> in Claude Code and select Authenticate.</p>
          <p v-else>Add a custom connector with the URL <code>https://{{ data.Hosts[0] ?? 'mcp.example.com' }}{{ data.Path }}</code> and the request header <code>Authorization</code> with the value <code>Bearer &lt;token&gt;</code>. To sign in instead, turn on OAuth in the settings.</p>
        </StepItem>
        <StepItem title="Publish the login page, for signing in"><p>Signing in also needs a public host for the Connector Auth gateway. Do not limit that one to the addresses of Anthropic, as your browser opens it.</p></StepItem>
      </StepList>
      <Notice kind="warning">Tool calls are written to the system log. Security events contain text sent by attackers, so be careful in chats with connectors that can change or send something.</Notice>
    </SectionCard>
  </Columns>

  <SectionCard title="Connections" description="Users who signed in">
    <DataTable :columns="['User', 'Connected', 'Last used', 'Expires if unused', 'Sign in again', '']" :rows="data && (data.Connections ?? [])" :row-key="row => row.ID" empty="No connection">
      <template #default="{ row }">
        <TableCell class="font-semibold">{{ row.Username }}</TableCell>
        <TableCell>{{ formatTime(row.Created) }}</TableCell>
        <TableCell>{{ formatTime(row.LastUsed) }}</TableCell>
        <TableCell>{{ formatTime(row.Expires) }}</TableCell>
        <TableCell>{{ row.Ends ? formatTime(row.Ends) : 'Renews automatically' }}</TableCell>
        <TableCell><IconButton :icon="Trash2Icon" label="Disconnect" variant="destructive-soft" @click="disconnect(row)" /></TableCell>
      </template>
    </DataTable>
  </SectionCard>

  <AccessTokens path="/api/mcp" :tokens="data && (data.Tokens ?? [])" placeholder="Claude connector" :lifetimes="lifetimes" default-lifetime="90" @change="reload" />
  <McpHostDialog v-if="data" v-model:open="hostOpen" :port="data.Settings.Port" :public-u-r-l="data.Settings.OAuth.PublicURL" @created="reload" />
</template>
