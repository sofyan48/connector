<script setup lang="ts">
import type { BanRequest } from '@/components/security/BanDialog.vue'
import { PlusIcon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import InkPanel from '@/components/common/InkPanel.vue'
import ListPager from '@/components/common/ListPager.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import BanDialog from '@/components/security/BanDialog.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { usePagedList } from '@/composables/usePagedList'
import { useRefresh } from '@/composables/useRefresh'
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
  MaxFailedCredentials: number
  BlockSecretFiles: boolean
  InspectBodies: boolean
  MaxAttackProbes: number
}
const form = reactive({ enabled: false, preview: false, paths: '' as number | string, window: '' as number | string, ban: '' as number | string, exempt: '', baits: '', maxBaits: '' as number | string, credentials: '' as number | string, blockSecrets: false, inspectBodies: false, attacks: '' as number | string })
const { data, reload } = useResource(() => api.get<{
  Settings: Settings
  BuiltinBaitPaths: string[]
}>('/api/scanprotect/get'))
const bans = usePagedList<{ Source: string, Reason: string, Expires: string, Manual: boolean }>('/api/scanprotect/bans')
useRefresh(() => bans.reload(), 5000)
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
    credentials: settings.MaxFailedCredentials,
    blockSecrets: settings.BlockSecretFiles,
    inspectBodies: settings.InspectBodies,
    attacks: settings.MaxAttackProbes,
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
    MaxFailedCredentials: number(form.credentials),
    BlockSecretFiles: form.blockSecrets,
    InspectBodies: form.inspectBodies,
    MaxAttackProbes: number(form.attacks),
  }
  if (await run(() => api.post('/api/scanprotect/set', { settings: JSON.stringify(settings) }), 'Scan protection updated')) {
    await load()
    bans.reload()
  }
}
/** Rest of a ban in percent of the current ban time */
function timeLeft(expires: string) {
  const minutes = (new Date(expires).getTime() - Date.now()) / 60_000
  return Math.min(Math.max(minutes / (data.value?.Settings.BanMinutes || 1) * 100, 2), 100)
}
const banning = ref<BanRequest>()
/** Go has no empty time, it sends the year 1 */
const isPermanent = (expires: string) => expires.startsWith('0001-')
async function unban(source: string) {
  await run(() => api.post('/api/scanprotect/unban', { source }), `${source} unbanned`)
  bans.reload()
}
</script>

<template>
  <BanDialog v-model="banning" @banned="bans.reload" />
  <PageHeader title="Scan Protection" description="Ban automated scanners for a limited time, on all hosts and the default site.">
    <template v-if="data" #badge><StatusBadge :variant="!data.Settings.Enabled ? 'secondary' : data.Settings.Preview ? 'warning' : 'success'">{{ !data.Settings.Enabled ? 'Off' : data.Settings.Preview ? 'Preview only' : 'Active' }}</StatusBadge></template>
  </PageHeader>
  <Columns aside>
    <SectionCard title="Detection" description="Bans clients that send the User-Agent of a known scanner or an exploit, use the server as a proxy, request trap paths such as /.git/config or /.env, look for the admin pages of several different products, guess credentials, attack many places of a site, or request many different paths that fail (4xx). A client that is banned again is banned twice as long each time.">
      <SwitchField v-model="form.enabled" label="Enable scan protection" />
      <SwitchField v-model="form.preview" label="Preview only" description="List and log what would be banned, without blocking anything" />
      <SwitchField v-model="form.inspectBodies" label="Inspect request bodies" description="Bans clients whose request body downloads a program to a temporary folder and runs it, opens a shell, adds an SSH key, runs PHP code, contains the callback address of an attack tool, or tests or attacks the script console of Jenkins. Only the first 8 KB of forms, JSON, XML and text are read. Use the preview first if your users post shell scripts, for example to a wiki or a CI server." />
      <SwitchField v-model="form.blockSecrets" label="Never serve secret files" description="Rejects requests for .env, .git, .svn, .ssh, .aws/credentials, .htpasswd and .npmrc in any folder of all hosts, and counts them as trap paths. Leave it off if a host has to serve such files, for example a file sync." />
      <div class="grid items-start gap-5 @sm:grid-cols-2 @3xl:grid-cols-4">
          <TextField v-model="form.paths" type="number" min="5" max="1000" label="Different failed paths" description="Ban after this many" />
          <TextField v-model="form.window" type="number" min="1" max="3600" label="Within (seconds)" description="Use several minutes, as AI agents pause between requests" />
          <TextField v-model="form.maxBaits" type="number" min="1" max="100" label="Different trap paths" description="Ban after this many. 2 is safer than 1, as a link on another website can cause a single request." />
          <TextField v-model="form.credentials" type="number" min="5" max="10000" label="Different refused credentials" description="Ban after this many tokens or passwords that got 401 or 403. Many users behind one address each count once." />
          <TextField v-model="form.attacks" type="number" min="0" max="1000" label="Different attacks" description="Ban after attacks on this many places, also if they succeed. 0 is off, 10 is a good start. Needs threat detection, common exploit blocking or OWASP rules on the host." />
          <TextField v-model="form.ban" type="number" min="1" max="43200" label="Ban for (minutes)" description="Doubles with each repeated ban, up to 7 days" />
      </div>
      <div class="grid items-start gap-5 @2xl:grid-cols-2">
        <TextField v-model="form.exempt" multiline rows="3" label="Never check these addresses" placeholder="203.0.113.0/24">
          One IP address or CIDR per line. Private addresses are never banned. Behind a CDN or another proxy, first set up <RouterLink to="/trusted-proxies">Trusted Proxies</RouterLink> and enable trusting proxy headers in the access rules of your hosts. Otherwise the address of the CDN is banned instead of the scanner.
        </TextField>
        <TextField v-model="form.baits" multiline rows="3" spellcheck="false" label="Your own trap paths" placeholder="/backup.zip" description="One per line, only paths that no visitor or page of yours requests. They have to match exactly, but letter case is ignored. Only failed requests count, so a path that exists on a host is not a trap there." />
      </div>
      <template #footer><ActionButton :disabled="!data" :action="save">Save</ActionButton></template>
    </SectionCard>

    <InkPanel class="self-start">
      <div>
        <p class="text-[3.25rem] leading-tight font-semibold tracking-[-0.03em] tabular-nums">{{ bans.total }}</p>
        <p class="text-muted-foreground">{{ data?.Settings.Preview ? 'clients would be banned now' : 'clients banned now' }}</p>
      </div>
      <div v-if="data" class="flex flex-col gap-3">
        <h2 class="font-medium">Built-in trap paths, always active</h2>
        <ul class="flex max-h-72 flex-wrap gap-2 overflow-y-auto">
          <li v-for="path in data.BuiltinBaitPaths" :key="path" class="bg-card rounded-md border px-2.5 py-1 font-mono text-xs break-all">{{ path }}</li>
        </ul>
      </div>
    </InkPanel>
  </Columns>

  <SectionCard title="Banned clients" description="Your own bans always apply. Automatic bans are cleared when you turn scan protection off or change its preview. All bans are kept when Connector restarts.">
    <template #action><Button size="sm" @click="banning = { ip: '' }"><PlusIcon data-icon="inline-start" /> Ban an address</Button></template>
    <SearchInput v-model="bans.search" placeholder="Search banned clients" />
    <DataTable :columns="['IP address', 'Reason', 'Until', '']" :rows="bans.rows" :error="bans.error" :row-key="row => row.Source" :empty="bans.search ? 'No banned client matches your search' : 'No banned client'">
      <template #default="{ row }">
        <TableCell><span class="font-mono font-medium">{{ row.Source }}</span> <Badge v-if="row.Manual" variant="secondary" class="ml-1">Manual</Badge><Badge v-else-if="data?.Settings.Preview" variant="warning" class="ml-1">Preview</Badge></TableCell>
        <TableCell class="break-words whitespace-normal">{{ row.Reason }}</TableCell>
        <TableCell v-if="isPermanent(row.Expires)" class="font-medium">Permanent</TableCell>
        <TableCell v-else>
          <p>{{ new Date(row.Expires).toLocaleString() }}</p>
          <span v-if="!row.Manual" aria-hidden="true" class="bg-muted mt-1.5 block h-1.5 max-w-48 overflow-hidden rounded-full"><span class="bg-mark-destructive block h-full rounded-full" :style="{ width: `${timeLeft(row.Expires)}%` }" /></span>
        </TableCell>
        <TableCell>
          <div class="flex justify-end gap-2">
            <Button variant="outline" size="sm" @click="banning = { ip: row.Source, reason: row.Reason }">Change</Button>
            <Button variant="outline" size="sm" @click="unban(row.Source)">Unban</Button>
          </div>
        </TableCell>
      </template>
    </DataTable>
    <ListPager v-model:page="bans.page" v-model:size="bans.pageSize" :total="bans.total" :pages="bans.pages" />
  </SectionCard>
</template>
