<script setup lang="ts">
import { reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import DataTable from '@/components/common/DataTable.vue'
import ListPager from '@/components/common/ListPager.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { usePagedList } from '@/composables/usePagedList'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

interface Settings {
  Enabled: boolean
  Preview: boolean
  MaxFailedPaths: number
  WindowSeconds: number
  BanMinutes: number
  ExemptIPs: string[] | null
  MaxBaitPaths: number
  BaitPaths: string[] | null
}
const form = reactive({ enabled: false, preview: false, paths: '' as number | string, window: '' as number | string, ban: '' as number | string, exempt: '', baits: '', maxBaits: '' as number | string })
const { data, reload } = useResource(() => api.get<{
  Settings: Settings
  BuiltinBaitPaths: string[]
}>('/api/scanprotect/get'))
const bans = usePagedList<{ Source: string, Reason: string, Expires: string }>('/api/scanprotect/bans')
async function load() {
  await reload()
  const settings = data.value?.Settings
  if (!settings) return
  Object.assign(form, {
    enabled: settings.Enabled,
    preview: settings.Preview,
    paths: settings.MaxFailedPaths,
    window: settings.WindowSeconds,
    ban: settings.BanMinutes,
    exempt: (settings.ExemptIPs ?? []).join('\n'),
    baits: (settings.BaitPaths ?? []).join('\n'),
    maxBaits: settings.MaxBaitPaths,
  })
}
load()

async function save() {
  const number = (value: number | string) => Math.trunc(Number(value)) || 0
  const settings: Settings = {
    Enabled: form.enabled,
    Preview: form.preview,
    MaxFailedPaths: number(form.paths),
    WindowSeconds: number(form.window),
    BanMinutes: number(form.ban),
    ExemptIPs: form.exempt.split('\n'),
    MaxBaitPaths: number(form.maxBaits),
    BaitPaths: form.baits.split('\n'),
  }
  if (await run(() => api.post('/api/scanprotect/set', { settings: JSON.stringify(settings) }), 'Scan protection updated')) {
    await load()
    bans.reload()
  }
}
async function unban(source: string) {
  await run(() => api.post('/api/scanprotect/unban', { source }), `${source} unbanned`)
  bans.reload()
}
</script>

<template>
  <PageHeader title="Scan Protection" description="Ban automated scanners for a limited time, on all hosts and the default site." />
  <SectionCard title="Detection" description="Bans clients that send the User-Agent of a known scanner, request trap paths such as /.git/config or /.env, or request many different paths that fail (4xx).">
    <div class="grid gap-x-8 gap-y-5 @2xl:grid-cols-2">
      <div class="flex min-w-0 flex-col gap-5">
        <SwitchField v-model="form.enabled" label="Enable scan protection" />
        <SwitchField v-model="form.preview" label="Preview only" description="List and log what would be banned, without blocking anything" />
        <div class="grid gap-5 @sm:grid-cols-2">
          <TextField v-model="form.paths" type="number" min="5" max="1000" label="Different failed paths" description="Ban after this many" />
          <TextField v-model="form.window" type="number" min="1" max="3600" label="Within (seconds)" description="Use several minutes, as AI agents pause between requests" />
          <TextField v-model="form.maxBaits" type="number" min="1" max="100" label="Different trap paths" description="Ban after this many. 2 is safer than 1, as a link on another website can cause a single request." />
          <TextField v-model="form.ban" type="number" min="1" max="43200" label="Ban for (minutes)" />
        </div>
      </div>
      <div class="flex min-w-0 flex-col gap-5">
        <TextField v-model="form.exempt" multiline rows="3" label="Never check these addresses" placeholder="203.0.113.0/24">
          One IP address or CIDR per line. Private addresses are never banned. Behind a CDN or another proxy, first set up <RouterLink to="/trusted-proxies">Trusted Proxies</RouterLink> and enable trusting proxy headers in the access rules of your hosts. Otherwise the address of the CDN is banned instead of the scanner.
        </TextField>
        <TextField v-model="form.baits" multiline rows="3" spellcheck="false" label="Your own trap paths" placeholder="/backup.zip" description="One per line, only paths that no visitor or page of yours requests. They have to match exactly, but letter case is ignored. Only failed requests count, so a path that exists on a host is not a trap there." />
        <details class="text-sm">
          <summary class="cursor-pointer font-medium">Built-in trap paths, always active</summary>
          <code class="text-muted-foreground mt-2 block text-xs break-all">{{ data?.BuiltinBaitPaths.join(', ') }}</code>
        </details>
      </div>
    </div>
    <template #footer><ActionButton :disabled="!data" :action="save">Save</ActionButton></template>
  </SectionCard>

  <SectionCard title="Banned clients" description="Bans are cleared when Connector restarts.">
    <template #action><Button variant="outline" size="sm" @click="bans.reload">Refresh</Button></template>
    <SearchInput v-model="bans.search" placeholder="Search banned clients" />
    <DataTable :columns="['IP address', 'Reason', 'Until', '']" :rows="bans.rows" :error="bans.error" :row-key="row => row.Source" :empty="bans.search ? 'No banned client matches your search' : 'No banned client'">
      <template #default="{ row }">
        <TableCell>{{ row.Source }} <Badge v-if="data?.Settings.Preview" variant="outline">Preview</Badge></TableCell>
        <TableCell class="break-words whitespace-normal">{{ row.Reason }}</TableCell>
        <TableCell>{{ new Date(row.Expires).toLocaleString() }}</TableCell>
        <TableCell><Button variant="outline" size="sm" @click="unban(row.Source)">Unban</Button></TableCell>
      </template>
    </DataTable>
    <ListPager v-model:page="bans.page" v-model:size="bans.pageSize" :total="bans.total" :pages="bans.pages" />
  </SectionCard>
</template>
