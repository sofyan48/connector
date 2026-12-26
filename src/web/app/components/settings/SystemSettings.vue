<script setup lang="ts">
import { computed, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import FileField from '@/components/common/FileField.vue'
import InkPanel from '@/components/common/InkPanel.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import { Button } from '@/components/ui/button'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api, withQuery } from '@/lib/api'
import { formatDuration } from '@/lib/format'
import { SOURCE_URL } from '@/lib/source'

interface GeoStatus {
  usingExternalDB: boolean
  databaseTime: number
  ipv4EntryCount: number
  ipv6EntryCount: number
  lastUpdateTime: number
  lastUpdateError: string
  autoUpdateEnabled: boolean
  nextUpdateTime: number
}
const { data: info } = useResource(() => api.get<{ Version: string, NodeUUID: string, Development: boolean, BootTime: number, EnableSshLoopback: boolean }>('/api/info/x'))
const time = (unix: number) => unix > 0 ? new Date(unix * 1000).toLocaleString() : 'Never'
const infoRows = computed(() => info.value && [
  ['Host UUID', info.value.NodeUUID],
  ['Version', info.value.Version],
  ['Build', info.value.Development ? 'Development' : 'Release'],
  ['Running since', `${time(info.value.BootTime)} (${formatDuration(Date.now() / 1000 - info.value.BootTime)})`],
  ['SSH to this server', info.value.EnableSshLoopback ? 'Allowed' : 'Not allowed'],
])

const { data: geo, error: geoError, reload: reloadGeo } = useResource(() => api.get<GeoStatus>('/api/geodb/updateStatus'))
const geoRows = computed(() => geo.value && [
  ['Source', geo.value.usingExternalDB ? 'Downloaded database' : 'Included in Connector, never updated'],
  ['Date', geo.value.usingExternalDB ? time(geo.value.databaseTime) : 'Same as this version of Connector'],
  ['Entries', `${geo.value.ipv4EntryCount.toLocaleString('en')} IPv4 and ${geo.value.ipv6EntryCount.toLocaleString('en')} IPv6 ranges`],
  ['Last update', time(geo.value.lastUpdateTime)],
  ...(geo.value.autoUpdateEnabled && geo.value.nextUpdateTime > 0 ? [['Next update', time(geo.value.nextUpdateTime)]] : []),
])
async function updateGeo() {
  await run(() => api.post('/api/geodb/updateNow', {}, 10 * 60_000), 'GeoIP database updated')
  await reloadGeo()
}
async function setAutoUpdate(enable: boolean) {
  await run(() => api.post('/api/geodb/autoUpdate', { enable }), 'Scheduled update changed')
  await reloadGeo()
}

const backup = ref('rules')
function download() {
  window.open(withQuery('/api/conf/export', { includeDB: backup.value === 'full' ? true : undefined }), '_blank', 'noopener')
}
const file = ref<File>()
async function restore() {
  if (!await confirm({ title: 'Restore this backup?', description: `${file.value!.name} replaces the current configuration. After a full snapshot, Connector shuts down and has to be started again.`, action: 'Restore backup' })) return
  const form = new FormData()
  form.append('file', file.value!)
  await run(() => api.uploadPlain('/api/conf/import', form), 'Configuration restored. Restart Connector to apply it.')
}
async function resetStatistics() {
  if (!await confirm({ title: 'Delete all statistics?', description: 'Every recorded day is deleted. This cannot be undone.', action: 'Delete all statistics' })) return
  await run(() => api.post('/api/analytic/resetAll', {}, 120_000), 'All statistics deleted')
}
</script>

<template>
  <InkPanel title="System information">
    <dl class="grid gap-x-8 gap-y-4 @md:grid-cols-2 @3xl:grid-cols-3">
      <div v-for="[label, value] in infoRows" :key="label"><dt class="text-muted-foreground text-[0.8125rem]">{{ label }}</dt><dd class="mt-0.5 font-medium break-all">{{ value }}</dd></div>
    </dl>
    <div class="text-muted-foreground space-y-1.5 border-t pt-4 text-[0.8125rem] [&_a]:underline">
      <p>Connector is a modified version of <a href="https://github.com/tobychui/zoraxy" target="_blank" rel="noopener noreferrer">Zoraxy</a>, changed by sofyan48 since December 2026. It is not affiliated with the authors of Zoraxy.</p>
      <p>Copyright © 2021-2026 tobychui and the Zoraxy contributors, © 2026 sofyan48.</p>
      <p>Free software under the <a href="https://www.gnu.org/licenses/agpl-3.0.html" target="_blank" rel="noopener noreferrer">GNU AGPL v3</a>: you may share and change it under the same license. It comes without any warranty. <a :href="SOURCE_URL" target="_blank" rel="noopener noreferrer">Get the source code</a></p>
    </div>
  </InkPanel>
  <div class="grid gap-5 *:min-w-0 xl:grid-cols-2">
    <SectionCard title="GeoIP database" description="Finds the country of visitors for access rules and statistics">
      <Notice v-if="geoError || geo?.lastUpdateError" kind="error">{{ geoError || `The last update failed: ${geo!.lastUpdateError}` }}</Notice>
      <dl class="grid gap-x-6 gap-y-2 text-sm sm:grid-cols-[auto_1fr]"><template v-for="[label, value] in geoRows" :key="label"><dt class="font-medium">{{ label }}</dt><dd class="text-muted-foreground">{{ value }}</dd></template></dl>
      <SwitchField :model-value="geo?.autoUpdateEnabled" label="Update every week" description="Counted from the start of Connector, with a random delay of up to 30 minutes" @update:model-value="on => setAutoUpdate(!!on)" />
      <p class="text-muted-foreground text-xs [&_a]:underline"><a href="https://db-ip.com" target="_blank" rel="noopener noreferrer">IP Geolocation by DB-IP</a>, licensed under <a href="https://creativecommons.org/licenses/by/4.0/" target="_blank" rel="noopener noreferrer">CC BY 4.0</a></p>
      <template #footer><ActionButton :action="updateGeo">Update now</ActionButton></template>
    </SectionCard>
    <SectionCard title="Back up" description="Download the configuration as a ZIP file. It has private keys, so keep it safe.">
      <SelectField v-model="backup" label="Content" :options="[{ value: 'rules', label: 'Hosts, redirections and certificates' }, { value: 'full', label: 'Full system snapshot' }]" />
      <template #footer><Button @click="download">Download backup</Button></template>
    </SectionCard>
    <SectionCard title="Restore">
      <Notice kind="warning">After a full snapshot, Connector shuts down. Make sure that something like systemd starts it again.</Notice>
      <FileField label="Backup file" accept=".zip" description="The current configuration is kept in ./conf_old with the time in its name" @select="files => file = files[0]" />
      <template #footer><ActionButton variant="destructive" :disabled="!file" :action="restore">Restore backup</ActionButton></template>
    </SectionCard>
    <SectionCard title="Statistics" description="To export or delete only some days, open Statistics">
      <template #footer><ActionButton variant="destructive" :action="resetStatistics">Delete all statistics</ActionButton><Button variant="outline" as-child><RouterLink to="/statistics">Open Statistics</RouterLink></Button></template>
    </SectionCard>
  </div>
</template>
