<script setup lang="ts">
import { InfoIcon, Trash2Icon } from '@lucide/vue'
import { ref, shallowRef } from 'vue'
import { toast } from 'vue-sonner'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import PluginDetails from '@/components/extensions/PluginDetails.vue'
import PluginGroups from '@/components/extensions/PluginGroups.vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePlugins } from '@/composables/usePlugins'
import { useResource } from '@/composables/useResource'
import { useSetting } from '@/composables/useSetting'
import { run } from '@/lib/action'
import { api, errorMessage } from '@/lib/api'
import { webLink } from '@/lib/network'
import type { Plugin } from '@/lib/plugins'
import { pluginIcon, pluginPath, pluginType, pluginVersion } from '@/lib/plugins'

const { plugins, error, refresh } = usePlugins()
// Starting and building can take a while
const timeout = 5 * 60_000
async function setEnabled(plugin: Plugin, on: boolean) {
  await run(() => api.post(`/api/plugins/${on ? 'enable' : 'disable'}`, { plugin_id: plugin.Spec.id }, timeout), on ? 'Plugin started' : 'Plugin stopped')
  await refresh()
}
const buildError = ref('')
async function rebuild(plugin: Plugin) {
  try {
    await api.post('/api/plugins/rebuild', { plugin_id: plugin.Spec.id }, timeout)
    toast.success('Plugin rebuilt')
  }
  catch (e) {
    buildError.value = errorMessage(e)
  }
  await refresh()
}
async function uninstall(plugin: Plugin) {
  if (!await confirm({ title: `Uninstall ${plugin.Spec.name}?`, description: 'The plugin and its folder are deleted. This cannot be undone.', action: 'Uninstall' })) return
  await run(() => api.post('/api/plugins/store/uninstall', { pluginID: plugin.Spec.id }, timeout), 'Plugin uninstalled')
  await refresh()
}

const selected = shallowRef<Plugin>()
const detailsOpen = ref(false)
async function showDetails(plugin: Plugin) {
  await run(async () => {
    selected.value = await api.get<Plugin>('/api/plugins/info', { plugin_id: plugin.Spec.id })
    detailsOpen.value = true
  })
}

const { value: autoReload } = useSetting('/api/plugins/developer/enableAutoReload', 'enabled', false, 'Auto reload updated')
const interval = ref<number | string>(1)
useResource(async () => interval.value = await api.get<number>('/api/plugins/developer/setAutoReloadInterval'))
const saveInterval = () => run(async () => {
  if (!(Number(interval.value) >= 1 && Number(interval.value) <= 60)) throw new Error('Enter 1 to 60 seconds')
  await api.post('/api/plugins/developer/setAutoReloadInterval', { interval: interval.value })
}, 'Interval updated')
</script>

<template>
  <PageHeader title="Plugins" description="Programs that add features to Connector. This feature is experimental.">
    <Button as-child><RouterLink to="/app-store">Open App Store</RouterLink></Button>
  </PageHeader>
  <SectionCard title="Installed plugins">
    <DataTable :columns="['Plugin', 'Type', 'Status', '']" :rows="plugins === undefined ? undefined : plugins ?? []" :error="error" :row-key="row => row.Spec.id" empty="No plugin installed. Install one from the App Store, or place it in the plugins folder.">
      <template #default="{ row }">
        <TableCell class="min-w-56 whitespace-normal">
          <div class="flex items-start gap-3">
            <img :src="pluginIcon(row.Spec.id)" alt="" class="size-11 rounded-xl">
            <div class="min-w-0">
              <p class="text-[0.9375rem] font-semibold">
                <RouterLink v-if="row.Enabled && row.Spec.ui_path" :to="pluginPath(row.Spec.id)" class="hover:underline">{{ row.Spec.name }}</RouterLink>
                <template v-else>{{ row.Spec.name }}</template>
              </p>
              <p class="text-muted-foreground text-[0.8125rem]">Version {{ pluginVersion(row.Spec) }} by {{ row.Spec.author }}</p>
              <p class="mt-1">{{ row.Spec.description }}</p>
              <a v-if="webLink(row.Spec.url)" :href="webLink(row.Spec.url)" target="_blank" rel="noopener noreferrer" class="text-muted-foreground font-mono text-xs break-all underline">{{ row.Spec.url }}</a>
            </div>
          </div>
        </TableCell>
        <TableCell>{{ pluginType(row.Spec) }}</TableCell>
        <TableCell><StatusBadge :variant="row.Enabled ? 'success' : 'secondary'">{{ row.Enabled ? 'Running' : 'Stopped' }}</StatusBadge></TableCell>
        <TableCell>
          <div class="flex justify-end gap-1">
            <ActionButton v-if="row.SupportHotRebuild" variant="ghost" size="sm" :action="() => rebuild(row)">Rebuild</ActionButton>
            <ActionButton variant="outline" size="sm" :action="() => setEnabled(row, !row.Enabled)">{{ row.Enabled ? 'Stop' : 'Start' }}</ActionButton>
            <IconButton :icon="InfoIcon" label="Details" @click="showDetails(row)" />
            <IconButton :icon="Trash2Icon" label="Uninstall" destructive @click="uninstall(row)" />
          </div>
        </TableCell>
      </template>
    </DataTable>
  </SectionCard>
  <Columns>
    <PluginGroups />

    <SectionCard title="For developers" description="Slows down the start of plugins and the handling of requests">
      <SwitchField v-model="autoReload" label="Reload plugins automatically" description="When the program file of a plugin changes. Start Connector with -dev=true to enable this from the start." />
      <TextField v-model="interval" type="number" min="1" max="60" label="Check interval (seconds)" />
      <template #footer><ActionButton :action="saveInterval">Save interval</ActionButton></template>
    </SectionCard>
  </Columns>

  <PluginDetails v-if="selected" v-model:open="detailsOpen" :spec="selected.Spec" :extra="[['Status', selected.Enabled ? 'Running' : 'Stopped'], ['Assigned port', String(selected.AssignedPort || '')], ['Folder', selected.RootDir]]" />
  <Dialog :open="!!buildError" @update:open="buildError = ''">
    <DialogContent class="sm:max-w-3xl">
      <DialogHeader><DialogTitle>The build failed</DialogTitle><DialogDescription>Output of the build</DialogDescription></DialogHeader>
      <pre class="ink max-h-[60svh] overflow-auto rounded-2xl p-5 font-mono text-[0.8125rem]/6">{{ buildError }}</pre>
    </DialogContent>
  </Dialog>
</template>
