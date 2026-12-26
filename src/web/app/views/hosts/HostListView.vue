<script setup lang="ts">
import { LockIcon, LockOpenIcon, PencilIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { useStorage } from '@vueuse/core'
import { computed, ref } from 'vue'
import ConnectionWire from '@/components/common/ConnectionWire.vue'
import type { WireState } from '@/components/common/ConnectionWire.vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import ListPager from '@/components/common/ListPager.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import type { UptimeRecord } from '@/components/monitoring/UptimeTarget.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Switch } from '@/components/ui/switch'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePagedList } from '@/composables/usePagedList'
import { usePolling } from '@/composables/usePolling'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { AccessRule, ProxyHost } from '@/lib/proxy'
import { authMethods, hostPath } from '@/lib/proxy'
import { tagHues } from '@/lib/tags'

const tag = ref('')
const hosts = usePagedList<ProxyHost>('/api/proxy/list', { method: 'post', params: () => ({ type: 'host', tag: tag.value }), remember: 'hosts_page' })
const { data: tags, reload: reloadTags } = useResource(async () => (await api.get<string[] | null>('/api/proxy/listTags') ?? []).sort())
const hues = computed(() => tagHues(tags.value ?? []))
const { data: accessRules } = useResource(() => api.get<AccessRule[]>('/api/access/list'))
const { data: listener } = useResource(async () => {
  const [tls, status] = await Promise.all([
    api.get<boolean>('/api/cert/tls'),
    api.get<{ Option: { Port: number } }>('/api/proxy/status'),
  ])
  return { tls, port: status.Option.Port }
})

const details = useStorage('httprp_detailView', false)
const columns = computed(() => ['Host', 'Connection', 'Destination', ...(details.value ? ['Access', 'Virtual directories', 'Ports'] : []), 'Tags', 'On', ''])

function siteUrl(name: string) {
  const { tls, port } = listener.value ?? { tls: true, port: 443 }
  return `${tls ? 'https' : 'http'}://${name}${port === 80 || port === 443 ? '' : `:${port}`}`
}
function accessName(host: ProxyHost) {
  const id = host.AccessFilterUUID || 'default'
  return accessRules.value?.find(rule => rule.ID === id)?.Name ?? (id === 'default' ? 'Default' : 'Unknown rule')
}

// The last check of each upstream, for hosts with the uptime monitor
const { data: checks } = usePolling<Record<string, UptimeRecord[] | null> | null>('/api/utm/list', 60_000)
function connection(host: ProxyHost): { state: WireState, label: string } {
  if (host.Disabled) return { state: 'off', label: 'Turned off' }
  const origins = host.ActiveOrigins ?? []
  if (!origins.length) return { state: 'off', label: 'No upstream' }
  const name = host.RootOrMatchingDomain.toLowerCase()
  const records = origins.flatMap((_, index) => {
    const id = origins.length > 1 ? `${name} (upstream:${index})` : name
    return Object.entries(checks.value ?? {}).find(([key]) => key.toLowerCase() === id)?.[1]?.at(-1) ?? []
  })
  if (host.DisableUptimeMonitor || !records.length) return { state: 'unknown', label: 'Not checked' }
  const offline = records.filter(record => !record.Online).length
  if (offline === records.length) return { state: 'error', label: 'Unreachable' }
  if (offline) return { state: 'warning', label: `${offline} of ${origins.length} offline` }
  const failing = records.find(record => record.StatusCode >= 500)
  if (failing) return { state: 'warning', label: `Error ${failing.StatusCode}` }
  return { state: 'ok', label: `Online, ${Math.max(...records.map(record => record.Latency))} ms` }
}

async function toggle(host: ProxyHost, enable: boolean) {
  await run(() => api.post('/api/proxy/toggle', { ep: host.RootOrMatchingDomain, enable }), enable ? 'Host enabled' : 'Host disabled')
  hosts.reload()
}
async function remove(host: ProxyHost) {
  const name = host.RootOrMatchingDomain
  if (!await confirm({ title: `Delete ${name}?`, description: 'The host and all its settings are removed. This cannot be undone.', action: 'Delete host' })) return
  if (await run(() => api.post('/api/proxy/del', { ep: name }), 'Host deleted')) {
    hosts.reload()
    reloadTags()
  }
}
</script>

<template>
  <PageHeader title="Hosts" description="Send requests for your domains to the servers behind Connector.">
    <Button as-child>
      <RouterLink to="/hosts/new"><PlusIcon data-icon="inline-start" /> Add host</RouterLink>
    </Button>
  </PageHeader>
  <Card>
    <CardContent class="flex min-w-0 flex-col gap-4">
      <div class="flex flex-wrap items-center gap-2.5">
        <SearchInput v-model="hosts.search" placeholder="Search hosts and targets" />
        <NativeSelect v-if="tags?.length" v-model="tag" aria-label="Filter by tag">
          <NativeSelectOption value="">All tags</NativeSelectOption>
          <NativeSelectOption v-for="name in tags" :key="name" :value="name">{{ name }}</NativeSelectOption>
        </NativeSelect>
        <div class="flex items-center gap-2 sm:ml-auto">
          <Switch id="details" v-model="details" />
          <Label for="details">Show details</Label>
        </div>
      </div>
      <DataTable :columns="columns" :rows="hosts.rows" :error="hosts.error" :row-key="host => host.RootOrMatchingDomain" :empty="hosts.search || tag ? 'No host matches your search' : 'No host yet. Add one to start proxying.'">
        <template #default="{ row: host }">
          <TableCell :class="{ 'opacity-60': host.Disabled }">
            <div class="flex items-center gap-2">
              <RouterLink :to="hostPath(host.RootOrMatchingDomain)" class="text-[0.9375rem] font-semibold hover:underline">{{ host.RootOrMatchingDomain }}</RouterLink>
              <LockOpenIcon v-if="!listener?.tls || host.BypassGlobalTLS" class="text-muted-foreground size-3.5" :aria-label="listener?.tls ? 'Also accepts plain HTTP' : 'Plain HTTP'" />
              <LockIcon v-else class="text-success size-3.5" aria-label="HTTPS only" />
            </div>
            <div class="text-muted-foreground flex flex-wrap gap-x-2 text-[0.8125rem]">
              <template v-for="name in [host.RootOrMatchingDomain, ...host.MatchingDomainAlias ?? []]" :key="name">
                <span v-if="name.includes('*')">{{ name }}</span>
                <a v-else :href="siteUrl(name)" target="_blank" rel="noopener" class="hover:underline">{{ name === host.RootOrMatchingDomain ? 'Open site' : name }}</a>
              </template>
            </div>
          </TableCell>
          <TableCell class="w-1/5"><ConnectionWire v-bind="connection(host)" /></TableCell>
          <TableCell class="font-mono text-[0.8125rem]">
            <Badge v-if="!host.ActiveOrigins?.length" variant="destructive">No active upstream</Badge>
            <div v-for="origin in host.ActiveOrigins" :key="origin.OriginIpOrDomain" class="flex items-center gap-1.5">
              {{ origin.OriginIpOrDomain }}
              <LockIcon v-if="origin.RequireTLS" class="size-3" :class="origin.SkipCertValidations ? 'text-warning' : 'text-success'" :aria-label="origin.SkipCertValidations ? 'TLS, not verified' : 'TLS'" />
            </div>
          </TableCell>
          <template v-if="details">
            <TableCell>
              <div>{{ host.AuthenticationProvider?.AuthMethod ? authMethods[host.AuthenticationProvider.AuthMethod]?.label : 'No login' }}</div>
              <div class="text-muted-foreground text-xs">{{ accessName(host) }}</div>
            </TableCell>
            <TableCell>
              <span v-if="!host.VirtualDirectories?.length" class="text-muted-foreground">None</span>
              <div v-for="vdir in host.VirtualDirectories" :key="vdir.MatchingPath"><code>{{ vdir.MatchingPath }}</code> → {{ vdir.BlockAccess ? 'Blocked' : vdir.Domain }}</div>
            </TableCell>
            <TableCell>
              <span v-if="!host.ListeningPorts?.length" class="text-muted-foreground">Main port</span>
              <div v-for="port in host.ListeningPorts" :key="port">{{ port }}</div>
            </TableCell>
          </template>
          <TableCell>
            <div class="flex flex-wrap gap-1.5">
              <button v-for="name in host.Tags" :key="name" type="button" :aria-label="`Show hosts with tag ${name}`" @click="tag = name">
                <Badge variant="tag" :style="{ '--tag-hue': hues[name] }">{{ name }}</Badge>
              </button>
            </div>
          </TableCell>
          <TableCell>
            <Switch :model-value="!host.Disabled" :aria-label="`Enable ${host.RootOrMatchingDomain}`" @update:model-value="on => toggle(host, on)" />
          </TableCell>
          <TableCell>
            <div class="flex justify-end">
              <IconButton :icon="PencilIcon" label="Edit" @click="$router.push(hostPath(host.RootOrMatchingDomain))" />
              <IconButton :icon="Trash2Icon" label="Delete" destructive @click="remove(host)" />
            </div>
          </TableCell>
        </template>
      </DataTable>
      <ListPager v-model:page="hosts.page" v-model:size="hosts.pageSize" :total="hosts.total" :pages="hosts.pages" />
    </CardContent>
  </Card>
</template>
