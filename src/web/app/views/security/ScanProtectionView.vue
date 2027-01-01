<script setup lang="ts">
import type { BanRequest } from '@/components/security/BanDialog.vue'
import { PlusIcon } from '@lucide/vue'
import { computed, reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import Disclosure from '@/components/common/Disclosure.vue'
import InkPanel from '@/components/common/InkPanel.vue'
import ListPager from '@/components/common/ListPager.vue'
import Notice from '@/components/common/Notice.vue'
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
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { usePagedList } from '@/composables/usePagedList'
import { useRefresh } from '@/composables/useRefresh'
import { createResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { formatCount, formatDuration } from '@/lib/format'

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
const { data, error, reload } = createResource(() => api.get<{
  Settings: Settings
  BuiltinBaitPaths: string[]
}>('/api/scanprotect/get'))

/** Show the saved settings in the form */
function reset() {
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
  saved.value = JSON.stringify(toSettings())
}
async function load() {
  await reload()
  if (!error.value) reset()
}

function toSettings(): Settings {
  const number = (value: number | string) => Math.trunc(Number(value)) || 0
  return {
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
}
/** The settings of the form when it was last loaded, as JSON */
const saved = ref('')
const changed = computed(() => !!saved.value && JSON.stringify(toSettings()) !== saved.value)
load()

async function save() {
  if (await run(() => api.post('/api/scanprotect/set', { settings: JSON.stringify(toSettings()) }), 'Scan protection updated')) {
    await load()
    bans.reload()
  }
}

interface Ban { Source: string, Reason: string, Expires: string, Manual: boolean }
const bans = usePagedList<Ban, { Automatic: number, Manual: number, Permanent: number }>('/api/scanprotect/bans')
useRefresh(() => bans.reload(), 5000)

const status = computed(() => {
  const settings = data.value?.Settings
  if (!settings) return
  if (!settings.Enabled) return { label: 'Off', variant: 'secondary', note: 'Scan protection is off' } as const
  if (settings.Preview) return { label: 'Preview only', variant: 'warning', note: 'Only listed, not blocked' } as const
  return { label: 'Active', variant: 'success', note: 'Found by scan protection' } as const
})
const cards = computed(() => {
  const counts = bans.data
  const settings = data.value?.Settings
  const enforced = counts && settings && counts.Manual + (settings.Preview ? 0 : counts.Automatic)
  const count = (value?: number) => value === undefined ? '-' : formatCount(value)
  return [
    { label: 'Blocked now', text: count(enforced), note: 'Clients that all hosts refuse' },
    { label: settings?.Preview ? 'Would be banned' : 'Automatic bans', text: count(counts?.Automatic), note: status.value?.note },
    { label: 'Your own bans', text: count(counts?.Manual), note: `${count(counts?.Permanent)} permanent` },
    { label: 'First ban lasts', text: settings ? formatDuration(settings.BanMinutes * 60).replace(/( 0[hm])+$/, '') : '-', note: 'Doubles each time, up to 7 days' },
  ]
})

const banning = ref<BanRequest>()
/** Go has no empty time, it sends the year 1 */
const isPermanent = (expires: string) => expires.startsWith('0001-')
function timeLeft(expires: string) {
  const seconds = (new Date(expires).getTime() - Date.now()) / 1000
  return seconds < 60 ? 'Less than a minute left' : `${formatDuration(seconds)} left`
}
async function unban(source: string) {
  await run(() => api.post('/api/scanprotect/unban', { source }), `${source} unbanned`)
  await bans.reload()
}
</script>

<template>
  <BanDialog v-model="banning" @banned="bans.reload" />
  <PageHeader title="Scan Protection" description="Ban automated scanners for a limited time, on all hosts and the default site.">
    <template v-if="status" #badge><StatusBadge :variant="status.variant">{{ status.label }}</StatusBadge></template>
    <Button @click="banning = { ip: '' }"><PlusIcon data-icon="inline-start" /> Ban an address</Button>
  </PageHeader>
  <Notice v-if="error" kind="error" title="The settings could not be loaded">{{ error }}</Notice>

  <InkPanel aria-label="Summary">
    <dl class="grid grid-cols-2 gap-x-7 gap-y-6 @4xl:grid-cols-4">
      <div v-for="card in cards" :key="card.label" class="flex min-w-0 flex-col gap-1 @4xl:not-first:border-l @4xl:not-first:pl-7">
        <dt class="text-muted-foreground">{{ card.label }}</dt>
        <dd class="text-[1.75rem] leading-tight font-semibold tracking-[-0.03em] tabular-nums @2xl:text-[2.5rem]">{{ card.text }}</dd>
        <dd class="text-muted-foreground text-[0.8125rem]">{{ card.note }}</dd>
      </div>
    </dl>
  </InkPanel>

  <Tabs default-value="bans">
    <TabsList>
      <TabsTrigger value="bans">Banned clients</TabsTrigger>
      <TabsTrigger value="settings">Settings</TabsTrigger>
    </TabsList>

    <TabsContent value="bans">
      <SectionCard title="Banned clients" description="Your own bans always apply. Automatic bans are cleared when you turn scan protection off or change its preview. All bans are kept when Connector restarts.">
        <SearchInput v-model="bans.search" placeholder="Search by address or reason" />
        <DataTable :columns="['IP address', 'Type', 'Reason', 'Until', '']" :rows="bans.rows" :error="bans.error" :row-key="row => row.Source" :empty="bans.search ? 'No banned client matches your search' : 'No banned client'">
          <template #default="{ row }">
            <TableCell class="font-mono font-medium">{{ row.Source }}</TableCell>
            <TableCell>
              <Badge v-if="row.Manual" variant="info">Manual</Badge>
              <Badge v-else-if="data?.Settings.Preview" variant="warning">Preview</Badge>
              <Badge v-else variant="secondary">Automatic</Badge>
            </TableCell>
            <TableCell class="min-w-56 wrap-anywhere whitespace-normal">{{ row.Reason }}</TableCell>
            <TableCell v-if="isPermanent(row.Expires)" class="font-medium">Permanent</TableCell>
            <TableCell v-else>
              <p class="font-medium tabular-nums">{{ timeLeft(row.Expires) }}</p>
              <p class="text-muted-foreground text-[0.8125rem] tabular-nums">{{ new Date(row.Expires).toLocaleString() }}</p>
            </TableCell>
            <TableCell>
              <div class="flex justify-end gap-2">
                <Button variant="info" size="sm" :aria-label="`Change the ban of ${row.Source}`" @click="banning = { ip: row.Source, reason: row.Reason }">Change</Button>
                <ActionButton variant="success" size="sm" :aria-label="`Unban ${row.Source}`" :action="() => unban(row.Source)">Unban</ActionButton>
              </div>
            </TableCell>
          </template>
        </DataTable>
        <ListPager v-model:page="bans.page" v-model:size="bans.pageSize" always :total="bans.total" :pages="bans.pages" />
      </SectionCard>
    </TabsContent>

    <TabsContent value="settings" class="flex flex-col gap-5">
      <Columns>
        <SectionCard title="Protection" description="Known scanners, exploits and attempts to use the server as a proxy are banned at the first request. Other clients are banned when they reach one of the limits below.">
          <SwitchField v-model="form.enabled" label="Enable scan protection" />
          <SwitchField v-model="form.preview" label="Preview only" description="List and log what would be banned, without blocking anything" />
          <TextField v-model="form.ban" type="number" min="1" max="43200" label="Ban for (minutes)" description="Doubles with each repeated ban, up to 7 days" />
        </SectionCard>
        <SectionCard title="Request checks" description="Optional checks for all hosts.">
          <SwitchField v-model="form.inspectBodies" label="Inspect request bodies" description="Bans clients whose request body downloads a program to a temporary folder and runs it, opens a shell, adds an SSH key, runs PHP code, contains the callback address of an attack tool, or tests or attacks the script console of Jenkins. Only the first 8 KB of forms, JSON, XML and text are read. Use the preview first if your users post shell scripts, for example to a wiki or a CI server." />
          <SwitchField v-model="form.blockSecrets" label="Never serve secret files" description="Rejects requests for .env, .git, .svn, .ssh, .aws/credentials, .htpasswd and .npmrc in any folder of all hosts, and counts them as trap paths. Leave it off if a host has to serve such files, for example a file sync." />
        </SectionCard>
      </Columns>

      <SectionCard title="Limits" description="A client is banned when it reaches one of these numbers within the time window.">
        <div class="grid items-start gap-5 @md:grid-cols-2 @4xl:grid-cols-3">
          <TextField v-model="form.window" type="number" min="1" max="3600" label="Within (seconds)" description="The time window. Use several minutes, as AI agents pause between requests." />
          <TextField v-model="form.paths" type="number" min="5" max="1000" label="Different failed paths" description="Requests that got a 4xx status" />
          <TextField v-model="form.maxBaits" type="number" min="1" max="100" label="Different trap paths" description="2 is safer than 1, as a link on another website can cause a single request" />
          <TextField v-model="form.credentials" type="number" min="5" max="10000" label="Different refused credentials" description="Tokens or passwords that got 401 or 403. Many users behind one address each count once." />
          <TextField v-model="form.attacks" type="number" min="0" max="1000" label="Different attacks" description="Places that were attacked, also if the requests succeed. 0 is off, 10 is a good start. Needs threat detection, common exploit blocking or OWASP rules on the host." />
        </div>
      </SectionCard>

      <Columns>
        <SectionCard title="Exceptions">
          <TextField v-model="form.exempt" multiline rows="5" spellcheck="false" class="font-mono" label="Never check these addresses" placeholder="203.0.113.0/24">
            One IP address or CIDR per line. Private addresses are never banned. Behind a CDN or another proxy, first set up <RouterLink to="/trusted-proxies">Trusted Proxies</RouterLink> and enable trusting proxy headers in the access rules of your hosts. Otherwise the address of the CDN is banned instead of the scanner.
          </TextField>
        </SectionCard>
        <SectionCard title="Trap paths">
          <TextField v-model="form.baits" multiline rows="5" spellcheck="false" class="font-mono" label="Your own trap paths" placeholder="/backup.zip" description="One per line, only paths that no visitor or page of yours requests. They have to match exactly, but letter case is ignored. Only failed requests count, so a path that exists on a host is not a trap there." />
          <Disclosure v-if="data" :title="`${data.BuiltinBaitPaths.length} built-in trap paths, always active`">
            <ul class="mt-3 flex max-h-72 flex-wrap gap-2 overflow-y-auto">
              <li v-for="path in data.BuiltinBaitPaths" :key="path" class="bg-muted rounded-md px-2.5 py-1 font-mono text-xs break-all">{{ path }}</li>
            </ul>
          </Disclosure>
        </SectionCard>
      </Columns>

      <div class="bg-card flex flex-wrap items-center justify-between gap-3 rounded-2xl border px-5 py-3.5 sm:px-6" :class="{ 'sticky bottom-4 z-10': changed }">
        <p :class="changed ? 'font-medium' : 'text-muted-foreground'" role="status">{{ changed ? 'You have unsaved changes' : 'No unsaved changes' }}</p>
        <div class="flex gap-2.5">
          <Button v-if="changed" variant="outline" @click="reset">Discard</Button>
          <ActionButton :disabled="!changed" :action="save">Save</ActionButton>
        </div>
      </div>
    </TabsContent>
  </Tabs>
</template>
