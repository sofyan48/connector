<script setup lang="ts">
import { Trash2Icon } from '@lucide/vue'
import { computed, reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import TextField from '@/components/common/TextField.vue'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { listMdnsHosts } from '@/lib/tools'

const path = '/api/tools/wol'
const macPattern = /^([\dA-F]{2}[:-]){5}[\dA-F]{2}$/i
const { data, error, reload } = useResource(() => api.get<{ ServerName: string, MacAddr: string }[]>(path))
const { data: found, reload: reloadFound } = useResource(listMdnsHosts)
const options = computed(() => {
  const saved = new Set(data.value?.map(row => row.MacAddr))
  return (found.value ?? []).flatMap(host => (host.MacAddr ?? []).filter(mac => macPattern.test(mac) && !saved.has(mac)).map(mac => ({ value: `${mac} ${host.HostName}`, label: `${host.HostName} (${mac})` })))
})

const form = reactive({ name: '', mac: '' })
const picked = ref('')
function pick(value: string | undefined) {
  if (!value) return
  const [mac = '', ...name] = value.split(' ')
  Object.assign(form, { mac, name: name.join(' ') })
}
async function add() {
  const done = await run(async () => {
    if (!form.name.trim()) throw new Error('Enter a name')
    if (!macPattern.test(form.mac.trim())) throw new Error('Enter a MAC address such as 00:1a:2b:3c:4d:5e')
    await api.post(path, { set: form.mac.trim(), name: form.name.trim() })
  }, 'Server added')
  if (!done) return
  Object.assign(form, { name: '', mac: '' })
  picked.value = ''
  reload()
}
const wake = (mac: string) => run(() => api.post(path, { wake: mac }), 'Wake up packet sent')
async function remove(row: { ServerName: string, MacAddr: string }) {
  if (!await confirm({ title: `Remove ${row.ServerName}?`, description: row.MacAddr, action: 'Remove server' })) return
  if (await run(() => api.post(path, { del: row.MacAddr }), 'Server removed')) reload()
}
</script>

<template>
  <SectionCard title="Wake on LAN" description="Wake up servers and devices with a magic packet">
    <DataTable :columns="['Name', 'MAC address', '']" :rows="data" :error="error" :row-key="row => row.MacAddr" empty="No saved server">
      <template #default="{ row }">
        <TableCell class="font-medium">{{ row.ServerName }}</TableCell>
        <TableCell class="font-mono text-xs">{{ row.MacAddr }}</TableCell>
        <TableCell>
          <div class="flex justify-end gap-1.5">
            <ActionButton variant="success" size="sm" :action="() => wake(row.MacAddr)">Wake up</ActionButton>
            <IconButton :icon="Trash2Icon" label="Remove" variant="destructive-soft" @click="remove(row)" />
          </div>
        </TableCell>
      </template>
    </DataTable>
    <SelectField v-if="options.length" v-model="picked" label="Fill in from mDNS" :options="[{ value: '', label: 'Select a server' }, ...options]" @update:model-value="pick" />
    <div class="grid gap-4 sm:grid-cols-2">
      <TextField v-model="form.name" label="Name" placeholder="NAS" />
      <TextField v-model="form.mac" label="MAC address" placeholder="00:1a:2b:3c:4d:5e" />
    </div>
    <template #footer>
      <ActionButton :action="add">Add server</ActionButton>
      <ActionButton variant="outline" :action="reloadFound">Refresh mDNS results</ActionButton>
    </template>
  </SectionCard>
</template>
