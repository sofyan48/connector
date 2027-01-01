<script setup lang="ts">
import { RefreshCwIcon, Trash2Icon } from '@lucide/vue'
import { reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import CodePanel from '@/components/common/CodePanel.vue'
import Columns from '@/components/common/Columns.vue'
import ConnectionWire from '@/components/common/ConnectionWire.vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import type { AccessToken } from '@/components/extensions/AccessTokens.vue'
import AccessTokens from '@/components/extensions/AccessTokens.vue'
import { Badge } from '@/components/ui/badge'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

interface Domain { domain: string, upstream: string, status: string, error?: string, certificate_expires?: string }
interface State {
  Settings: { Enabled: boolean, Redirects: boolean, Upstreams: string[] | null, Targets: string[] | null }
  /** Why certificates cannot be obtained */
  Problem: string
  Tokens: AccessToken[] | null
  Domains: Domain[] | null
}
const form = reactive({ enabled: false, redirects: false, upstreams: '', targets: '' })
const { data, error, loading, reload } = useResource(async () => {
  const state = await api.get<State>('/api/domainapi/get')
  Object.assign(form, { enabled: state.Settings.Enabled, redirects: state.Settings.Redirects, upstreams: (state.Settings.Upstreams ?? []).join('\n'), targets: (state.Settings.Targets ?? []).join('\n') })
  return state
})
async function save() {
  if (await run(() => api.post('/api/domainapi/set', form), 'Domain API settings updated')) await reload()
}
async function remove({ domain }: Domain) {
  if (!await confirm({ title: `Remove ${domain}?`, description: 'Its host and certificate are deleted too. This cannot be undone.', action: 'Remove domain' })) return
  if (await run(() => api.post('/api/domainapi/domain/remove', { domain }), 'Domain removed')) reload()
}
const statusVariants: Record<string, 'success' | 'destructive' | 'warning'> = { active: 'success', failed: 'destructive' }
const lifetimes = [{ value: '90', label: '90 days' }, { value: '365', label: '1 year' }, { value: '0', label: 'No expiry' }]
const url = `${location.origin}/api/v1/domains/customer.com`
const redirectUrl = `${location.origin}/api/v1/redirects/old-customer.com`
const example = `# Add a domain, or check it again
curl -X PUT -H "Authorization: Bearer <token>" ${url}

# Status: waiting_dns, issuing, active or failed
curl -H "Authorization: Bearer <token>" ${url}

# Remove it
curl -X DELETE -H "Authorization: Bearer <token>" ${url}

# Redirect a domain, if redirects are allowed. Add it as a domain too to get a certificate
curl -X PUT -H "Authorization: Bearer <token>" -d '{"target": "https://www.example.com"}' ${redirectUrl}`
</script>

<template>
  <PageHeader title="Domain API" description="Lets your own application add and remove the domains of its customers. Each one gets a host, and a certificate once its DNS records point to this server." />
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Notice v-if="data?.Problem" kind="warning" title="Certificates cannot be obtained at the moment">{{ data.Problem }}</Notice>
  <Columns>
    <SectionCard title="Settings">
      <SwitchField v-model="form.enabled" label="Enable the API" description="Domains that were already added keep working while it is off" />
      <SwitchField v-model="form.redirects" label="Allow redirects" description="Every token can then send visitors of unused domains and of its own domains to any address. Existing redirects keep working while it is off" />
      <TextField v-model="form.upstreams" multiline rows="3" spellcheck="false" label="Allowed upstreams, one per line" placeholder="http://10.0.0.5:3000" description="The first one is used unless the application asks for another one of this list" />
      <TextField v-model="form.targets" multiline rows="3" spellcheck="false" label="DNS targets, one per line" placeholder="edge.example.com" description="Public addresses or hostnames of this server. A certificate is only requested when all addresses of a domain are among them, so domains behind a CDN stay in the state waiting_dns." />
      <template #footer><ActionButton :disabled="!data" :action="save">Save</ActionButton></template>
    </SectionCard>

    <AccessTokens path="/api/domainapi" :tokens="data && (data.Tokens ?? [])" placeholder="My application" :lifetimes="lifetimes" default-lifetime="365" @change="reload" />
  </Columns>

  <SectionCard title="Domains">
    <template #action><IconButton :icon="RefreshCwIcon" label="Refresh" :pending="loading" @click="reload" /></template>
    <DataTable :columns="['Domain', { hidden: 'Direction' }, 'Upstream', 'Status', 'Certificate expires', '']" :rows="data && (data.Domains ?? [])" :row-key="row => row.domain" empty="No domain">
      <template #default="{ row }">
        <TableCell class="font-semibold">{{ row.domain }}</TableCell>
        <TableCell class="w-1/6"><ConnectionWire :state="row.status === 'active' ? 'ok' : row.status === 'failed' ? 'error' : 'warning'" /></TableCell>
        <TableCell class="font-mono text-[0.8125rem]">{{ row.upstream }}</TableCell>
        <TableCell class="whitespace-normal"><Badge :variant="statusVariants[row.status] ?? 'warning'">{{ row.status }}</Badge><p v-if="row.error" class="text-destructive mt-1 text-[0.8125rem]">{{ row.error }}</p></TableCell>
        <TableCell>{{ row.certificate_expires ? new Date(row.certificate_expires).toLocaleDateString() : '–' }}</TableCell>
        <TableCell><IconButton :icon="Trash2Icon" label="Remove" variant="destructive-soft" @click="remove(row)" /></TableCell>
      </template>
    </DataTable>
  </SectionCard>

  <CodePanel title="Usage" description="The API is part of this management interface. Reach it through a private network, and do not open the management port to the internet." :code="example">
    <p class="text-muted-foreground">Your application must check that a customer owns a domain before adding it. For subdomains of your own domain, use one host such as *.app.example.com with a wildcard certificate instead, as the API refuses domains that another host already serves.</p>
  </CodePanel>
</template>
