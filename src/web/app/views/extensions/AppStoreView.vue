<script setup lang="ts">
import { ActivityIcon, BlocksIcon, HardDriveIcon, KeyRoundIcon, LayoutGridIcon, ListIcon, NetworkIcon, ShieldIcon, Trash2Icon, WaypointsIcon } from '@lucide/vue'
import { useStorage } from '@vueuse/core'
import type { Component } from 'vue'
import { computed, ref, shallowRef } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import type { Tone } from '@/components/common/IconTile.vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import IconTile from '@/components/common/IconTile.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import PluginDetails from '@/components/extensions/PluginDetails.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardFooter } from '@/components/ui/card'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePlugins } from '@/composables/usePlugins'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { webLink } from '@/lib/network'
import type { PluginSpec } from '@/lib/plugins'
import { pluginType, pluginVersion } from '@/lib/plugins'

interface StoreApp { IconPath: string, PluginIntroSpect: PluginSpec, DownloadURLs: Record<string, string> | null, Source: string }
interface Source { url: string, official: boolean }
interface Update { pluginID: string, installedVersion: string, latestVersion: string, updateAvailable: boolean }

const timeout = 5 * 60_000
const listView = useStorage('connector_app_store_list', false)
const { plugins, refresh } = usePlugins()
const { data: apps, error, reload: reloadApps } = useResource(async () => await api.get<StoreApp[] | null>('/api/plugins/store/list', {}, timeout) ?? [])
const { data: updates, reload: reloadUpdates } = useResource(async () => new Map((await api.get<Update[] | null>('/api/plugins/store/checkUpdates', {}, timeout) ?? []).filter(update => update.updateAvailable).map(update => [update.pluginID, update])))
const { data: sources, error: sourcesError, reload: reloadSources } = useResource(async () => await api.get<Source[] | null>('/api/plugins/store/sources') ?? [])
const reloadAll = () => Promise.all([refresh(), reloadApps(), reloadUpdates(), reloadSources()])

// The store has no categories, so they come from the words an app describes itself with
const keywords: [string, RegExp][] = [
  ['Security', /block|ban|firewall|shield|fail2ban|security|waf/],
  ['Monitoring', /monitor|uptime|metrics|prometheus|exporter|status|resource|stats/],
  ['Networking', /dns|network|tunnel|ztnc|zerotier|wireguard|vpn/],
  ['Storage', /file|webdav|storage|backup|disk/],
  ['Authentication', /auth|sso|login|otp/],
]
function category({ PluginIntroSpect: spec }: StoreApp) {
  const text = `${spec.name} ${spec.description} ${spec.id}`.toLowerCase()
  return keywords.find(([, pattern]) => pattern.test(text))?.[0] ?? (spec.type === 0 ? 'Traffic management' : 'Utilities')
}
const looks: Record<string, { icon: Component, tone: Tone, color: string }> = {
  'Security': { icon: ShieldIcon, tone: 'destructive', color: 'bg-destructive-soft text-destructive' },
  'Monitoring': { icon: ActivityIcon, tone: 'success', color: 'bg-success-soft text-success' },
  'Networking': { icon: NetworkIcon, tone: 'info', color: 'bg-info-soft text-info' },
  'Storage': { icon: HardDriveIcon, tone: 'warning', color: 'bg-warning-soft text-warning' },
  'Authentication': { icon: KeyRoundIcon, tone: 'violet', color: 'bg-violet-soft text-violet' },
  'Traffic management': { icon: WaypointsIcon, tone: 'info', color: 'bg-info-soft text-info' },
}
const look = (app: StoreApp) => looks[category(app)] ?? { icon: BlocksIcon, tone: 'muted' as const, color: 'bg-muted text-muted-foreground' }
const compareVersions = (a: PluginSpec, b: PluginSpec) => a.version_major - b.version_major || a.version_minor - b.version_minor || a.version_patch - b.version_patch
const orders: Record<string, { label: string, compare: (a: PluginSpec, b: PluginSpec) => number }> = {
  name: { label: 'Name, A to Z', compare: (a, b) => a.name.localeCompare(b.name) },
  nameDesc: { label: 'Name, Z to A', compare: (a, b) => b.name.localeCompare(a.name) },
  version: { label: 'Highest version', compare: (a, b) => compareVersions(b, a) },
  author: { label: 'Author', compare: (a, b) => a.author.localeCompare(b.author) || a.name.localeCompare(b.name) },
}

const search = ref('')
const categoryFilter = ref('')
const sourceFilter = ref('')
const platformFilter = ref('')
const statusFilter = ref('')
const order = ref('name')
const categories = computed(() => [...new Set(apps.value?.map(category))].sort())
const platforms = computed(() => [...new Set(apps.value?.flatMap(app => Object.keys(app.DownloadURLs ?? {})))].sort())
const isInstalled = (id: string) => plugins.value?.some(plugin => plugin.Spec.id === id)
const visible = computed(() => {
  const text = search.value.trim().toLowerCase()
  const newest = new Map<string, StoreApp>()
  for (const app of apps.value ?? []) {
    const spec = app.PluginIntroSpect
    if (sourceFilter.value && app.Source !== sourceFilter.value) continue
    // The same app can be in more than one source
    const known = newest.get(spec.id)
    if (!known || compareVersions(spec, known.PluginIntroSpect) > 0) newest.set(spec.id, app)
  }
  return [...newest.values()].filter((app) => {
    const spec = app.PluginIntroSpect
    return `${spec.name} ${spec.description} ${spec.author} ${spec.id}`.toLowerCase().includes(text)
      && (!categoryFilter.value || category(app) === categoryFilter.value)
      && (!platformFilter.value || platformFilter.value in (app.DownloadURLs ?? {}))
      && (!statusFilter.value || (statusFilter.value === 'updates' ? updates.value?.has(spec.id) : isInstalled(spec.id)))
  }).sort((a, b) => orders[order.value]!.compare(a.PluginIntroSpect, b.PluginIntroSpect))
})
function sourceName(source: Source) {
  if (source.official) return 'Official'
  try {
    return new URL(source.url).hostname
  }
  catch {
    return source.url
  }
}
function icon(app: StoreApp) {
  return app.IconPath.startsWith('/') ? app.IconPath : webLink(app.IconPath)
}

async function resync() {
  if (await run(() => api.post('/api/plugins/store/resync', {}, timeout), 'App list updated')) await reloadAll()
}
async function install({ PluginIntroSpect: spec, Source }: StoreApp) {
  if (!await confirm({ title: `Install ${spec.name}?`, description: `Apps run as programs on this server, so only install ones you trust. This one is by ${spec.author}, from ${Source}.`, action: 'Install', destructive: false })) return
  if (await run(() => api.post('/api/plugins/store/install', { pluginID: spec.id }, timeout), 'App installed')) await reloadAll()
}
async function update({ PluginIntroSpect: spec }: StoreApp) {
  const info = updates.value!.get(spec.id)!
  if (!await confirm({ title: `Update ${spec.name}?`, description: `From version ${info.installedVersion} to ${info.latestVersion}.`, action: 'Update', destructive: false })) return
  if (await run(() => api.post('/api/plugins/store/update', { pluginID: spec.id }, timeout), 'App updated')) await reloadAll()
}
const selected = shallowRef<StoreApp>()
const detailsOpen = ref(false)
function showDetails(app: StoreApp) {
  selected.value = app
  detailsOpen.value = true
}

const newSource = ref('')
async function addSource() {
  if (!await run(() => api.post('/api/plugins/store/sources/add', { url: newSource.value.trim() }, timeout), 'Source added')) return
  newSource.value = ''
  await reloadAll()
}
async function removeSource(source: Source) {
  if (!await confirm({ title: 'Remove this source?', description: `Its apps are no longer listed. Installed ones are kept. ${source.url}`, action: 'Remove source' })) return
  if (await run(() => api.post('/api/plugins/store/sources/remove', { url: source.url }, timeout), 'Source removed')) await reloadAll()
}
</script>

<template>
  <PageHeader title="App Store" :description="apps ? `${apps.length} apps, ${plugins?.length ?? 0} installed, ${updates?.size ?? 0} with an update` : 'Plugins that you can install'">
    <IconButton :icon="listView ? LayoutGridIcon : ListIcon" :label="listView ? 'Show as cards' : 'Show as list'" @click="listView = !listView" />
    <ActionButton variant="outline" :action="resync">Update app list</ActionButton>
  </PageHeader>
  <div class="grid gap-2.5 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-6">
    <SearchInput v-model="search" class="sm:w-full" placeholder="Search apps" />
    <NativeSelect v-model="categoryFilter" class="w-full" aria-label="Category"><NativeSelectOption value="">All categories</NativeSelectOption><NativeSelectOption v-for="name in categories" :key="name" :value="name">{{ name }}</NativeSelectOption></NativeSelect>
    <NativeSelect v-model="sourceFilter" class="w-full" aria-label="Source"><NativeSelectOption value="">All sources</NativeSelectOption><NativeSelectOption v-for="source in sources" :key="source.url" :value="source.url">{{ sourceName(source) }}</NativeSelectOption></NativeSelect>
    <NativeSelect v-model="platformFilter" class="w-full" aria-label="Platform"><NativeSelectOption value="">All platforms</NativeSelectOption><NativeSelectOption v-for="name in platforms" :key="name" :value="name">{{ name }}</NativeSelectOption></NativeSelect>
    <NativeSelect v-model="statusFilter" class="w-full" aria-label="Status"><NativeSelectOption value="">All apps</NativeSelectOption><NativeSelectOption value="installed">Installed</NativeSelectOption><NativeSelectOption value="updates">With an update</NativeSelectOption></NativeSelect>
    <NativeSelect v-model="order" class="w-full" aria-label="Order"><NativeSelectOption v-for="(item, key) in orders" :key="key" :value="key">{{ item.label }}</NativeSelectOption></NativeSelect>
  </div>
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Skeleton v-else-if="!apps" class="h-64" />
  <Notice v-else-if="!visible.length">{{ apps.length ? 'No app matches the filters.' : 'The app list is empty. Update it to load the apps.' }}</Notice>
  <Card v-else-if="listView" class="py-0">
    <ul class="divide-y">
      <li v-for="app in visible" :key="app.PluginIntroSpect.id" class="flex flex-wrap items-center gap-3 px-5 py-3.5 sm:px-6">
        <img v-if="icon(app)" :src="icon(app)" alt="" loading="lazy" referrerpolicy="no-referrer" class="size-9 rounded-lg object-contain">
        <IconTile v-else small :icon="look(app).icon" :tone="look(app).tone" />
        <div class="min-w-0 flex-[1_1_16rem]">
          <h2 class="font-semibold">{{ app.PluginIntroSpect.name }} <span class="text-muted-foreground font-normal">{{ pluginVersion(app.PluginIntroSpect) }} by {{ app.PluginIntroSpect.author }}</span></h2>
          <p class="text-muted-foreground line-clamp-1 text-sm">{{ app.PluginIntroSpect.description }}</p>
        </div>
        <Badge variant="secondary" class="max-lg:hidden">{{ category(app) }}</Badge>
        <Button variant="ghost" size="sm" @click="showDetails(app)">Details</Button>
        <ActionButton v-if="updates?.has(app.PluginIntroSpect.id)" size="sm" :action="() => update(app)">Update to {{ updates.get(app.PluginIntroSpect.id)!.latestVersion }}</ActionButton>
        <Badge v-else-if="isInstalled(app.PluginIntroSpect.id)" variant="success">Installed</Badge>
        <ActionButton v-else size="sm" :action="() => install(app)">Install</ActionButton>
      </li>
    </ul>
  </Card>
  <div v-else class="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
    <Card v-for="app in visible" :key="app.PluginIntroSpect.id" class="gap-4 pt-0">
      <div class="flex h-26 items-center justify-center" :class="look(app).color">
        <img v-if="icon(app)" :src="icon(app)" alt="" loading="lazy" referrerpolicy="no-referrer" class="size-14 rounded-xl object-contain">
        <component :is="look(app).icon" v-else class="size-10" :stroke-width="1.6" />
      </div>
      <CardContent class="flex flex-1 flex-col gap-3">
        <div>
          <h2 class="text-[1.0625rem] font-semibold wrap-anywhere">{{ app.PluginIntroSpect.name }}</h2>
          <p class="text-muted-foreground text-[0.8125rem]">Version {{ pluginVersion(app.PluginIntroSpect) }} by {{ app.PluginIntroSpect.author }}</p>
        </div>
        <p class="line-clamp-3">{{ app.PluginIntroSpect.description }}</p>
        <div class="mt-auto flex flex-wrap gap-1.5"><Badge variant="secondary">{{ category(app) }}</Badge><Badge variant="secondary">{{ pluginType(app.PluginIntroSpect) }}</Badge></div>
      </CardContent>
      <CardFooter class="gap-2">
        <ActionButton v-if="updates?.has(app.PluginIntroSpect.id)" size="sm" :action="() => update(app)">Update to {{ updates.get(app.PluginIntroSpect.id)!.latestVersion }}</ActionButton>
        <Badge v-else-if="isInstalled(app.PluginIntroSpect.id)" variant="success">Installed</Badge>
        <ActionButton v-else size="sm" :action="() => install(app)">Install</ActionButton>
        <Button variant="ghost" size="sm" class="ml-auto" @click="showDetails(app)">Details</Button>
      </CardFooter>
    </Card>
  </div>

  <SectionCard title="Sources" description="Each source is the address of a JSON file in the format of the official plugin list">
    <DataTable :columns="['Address', 'Type', '']" :rows="sources" :error="sourcesError" :row-key="row => row.url" empty="No source">
      <template #default="{ row }">
        <TableCell class="font-mono text-[0.8125rem] break-all whitespace-normal">{{ row.url }}</TableCell>
        <TableCell><Badge :variant="row.official ? 'success' : 'secondary'">{{ row.official ? 'Official' : 'Community' }}</Badge></TableCell>
        <TableCell><IconButton v-if="!row.official" :icon="Trash2Icon" label="Remove" destructive @click="removeSource(row)" /></TableCell>
      </template>
    </DataTable>
    <TextField v-model="newSource" type="url" label="New source" placeholder="https://example.com/plugins/index.json" />
    <template #footer><ActionButton :disabled="!newSource.trim()" :action="addSource">Add source</ActionButton></template>
  </SectionCard>
  <p class="text-muted-foreground text-sm [&_a]:underline">
    <a href="https://sofyan48.github.io/connector/plugins/html/" target="_blank" rel="noopener noreferrer">Documentation for users and developers</a>,
    <a href="https://github.com/aroz-online/zoraxy-official-plugins/issues" target="_blank" rel="noopener noreferrer">request an app</a>
  </p>
  <PluginDetails v-if="selected" v-model:open="detailsOpen" :spec="selected.PluginIntroSpect" :extra="[['Category', category(selected)], ['Source', selected.Source], ['Platforms', Object.keys(selected.DownloadURLs ?? {}).join(', ')]]" />
</template>
