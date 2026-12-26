<script setup lang="ts">
import { ref, watch } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import { Switch } from '@/components/ui/switch'
import { TableCell } from '@/components/ui/table'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { Plugin } from '@/lib/plugins'
import { pluginIcon } from '@/lib/plugins'
import { useHostsStore } from '@/stores/hosts'
import { usePluginsStore } from '@/stores/plugins'

/** Which router plugins handle the hosts with a tag */
const store = usePluginsStore()
const hosts = useHostsStore()
hosts.loadTags()
const tag = ref('')
const { data: assigned, error, reload } = useResource(async () => {
  if (!tag.value) return []
  return (await api.get<Plugin[] | null>('/api/plugins/groups/list', { tag: tag.value }) ?? []).map(plugin => plugin.Spec.id)
})
watch([tag, () => store.plugins], reload)
async function assign(id: string, on: boolean) {
  await run(() => api.post(`/api/plugins/groups/${on ? 'add' : 'remove'}`, { tag: tag.value, plugin_id: id }), on ? 'Plugin assigned' : 'Plugin removed from the tag')
  await reload()
}
</script>

<template>
  <SectionCard title="Assign to hosts" description="A router plugin handles the requests of all hosts that have the same tag">
    <SelectField v-model="tag" label="Tag" :options="[{ value: '', label: hosts.tags && !hosts.tags.length ? 'No tags, add one to a host first' : 'Select a tag' }, ...(hosts.tags ?? []).map(value => ({ value, label: value }))]" />
    <DataTable v-if="tag" :columns="['Plugin', 'Assigned']" :rows="store.plugins?.filter(plugin => plugin.Spec.type === 0)" :error="error" :row-key="row => row.Spec.id" empty="No router plugin installed">
      <template #default="{ row }">
        <TableCell class="whitespace-normal">
          <div class="flex items-center gap-3">
            <img :src="pluginIcon(row.Spec.id)" alt="" class="size-9 rounded-lg">
            <div><p class="font-medium">{{ row.Spec.name }}</p><p class="text-muted-foreground text-[0.8125rem]">{{ row.Spec.description }}</p></div>
          </div>
        </TableCell>
        <TableCell><Switch :model-value="!!assigned?.includes(row.Spec.id)" :aria-label="`Assign ${row.Spec.name} to ${tag}`" @update:model-value="on => assign(row.Spec.id, on)" /></TableCell>
      </template>
    </DataTable>
  </SectionCard>
</template>
