<script setup lang="ts">
import { Trash2Icon } from '@lucide/vue'
import { useStorage } from '@vueuse/core'
import { computed, ref, watch } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import ListPager from '@/components/common/ListPager.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import AccessTokens, { formatTime } from '@/components/extensions/AccessTokens.vue'
import McpGuide from '@/components/extensions/McpGuide.vue'
import McpSettings from '@/components/extensions/McpSettings.vue'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { McpConnection, McpState } from '@/lib/mcpSetup'

const { data, error, reload } = useResource(() => api.get<McpState>('/api/mcp/get'))

async function disconnect(connection: McpConnection) {
  if (!await confirm({ title: `Disconnect ${connection.Username}?`, description: 'The AI client has to sign in again.', action: 'Disconnect' })) return
  if (await run(() => api.post('/api/mcp/connection/revoke', { id: connection.ID }), 'Connection revoked')) reload()
}

const search = ref('')
const page = ref(1)
// Shared with the other lists, see usePagedList
const pageSize = useStorage('list_pageSize', 20)
const connections = computed(() => (data.value?.Connections ?? []).filter(({ Username }) => Username.toLowerCase().includes(search.value.trim().toLowerCase())))
const pages = computed(() => Math.max(1, Math.ceil(connections.value.length / pageSize.value)))
watch([search, pageSize], () => page.value = 1)
watch(pages, count => page.value = Math.min(page.value, count))

const lifetimes = [{ value: '30', label: '30 days' }, { value: '90', label: '90 days' }, { value: '365', label: '1 year' }, { value: '0', label: 'No expiry' }]
</script>

<template>
  <PageHeader title="MCP" description="Lets an AI client such as Claude read your hosts, traffic and security events. It cannot change anything.">
    <template #badge><StatusBadge v-if="data" :variant="data.Running ? 'success' : data.Error ? 'destructive' : 'secondary'">{{ data.Running ? 'Running' : data.Error ? 'Not running' : 'Off' }}</StatusBadge></template>
    <Button variant="outline" as-child><a href="https://sofyan48.github.io/connector/mcp.html" target="_blank" rel="noopener noreferrer">Guide</a></Button>
  </PageHeader>
  <Notice v-if="error || data?.Error" kind="error">{{ error || data?.Error }}</Notice>

  <template v-if="data">
    <McpSettings :state="data" @saved="reload" />

    <AccessTokens path="/api/mcp" :tokens="data.Tokens ?? []" placeholder="Claude" :lifetimes="lifetimes" default-lifetime="90" @change="reload" />

    <McpGuide v-if="data.Settings.Enabled" :state="data" />

    <SectionCard v-if="data.Connections?.length" title="Connections" description="Users who signed in">
      <SearchInput v-if="(data.Connections?.length ?? 0) > 5" v-model="search" placeholder="Search users" />
      <DataTable :columns="['User', 'Connected', 'Last used', 'Expires if unused', 'Sign in again', '']" :rows="connections.slice((page - 1) * pageSize, page * pageSize)" :row-key="row => row.ID" :empty="search ? 'No connection matches your search' : 'No connection'">
        <template #default="{ row }">
          <TableCell class="font-semibold">{{ row.Username }}</TableCell>
          <TableCell>{{ formatTime(row.Created) }}</TableCell>
          <TableCell>{{ formatTime(row.LastUsed) }}</TableCell>
          <TableCell>{{ formatTime(row.Expires) }}</TableCell>
          <TableCell>{{ row.Ends ? formatTime(row.Ends) : 'Renews automatically' }}</TableCell>
          <TableCell><IconButton :icon="Trash2Icon" label="Disconnect" variant="destructive-soft" @click="disconnect(row)" /></TableCell>
        </template>
      </DataTable>
      <ListPager v-model:page="page" v-model:size="pageSize" :total="connections.length" :pages="pages" />
    </SectionCard>
  </template>
</template>
