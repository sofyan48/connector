<script setup lang="ts">
import { CloudIcon, GlobeIcon, PencilIcon, PlusIcon, Trash2Icon, WaypointsIcon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import DataTable from '@/components/common/DataTable.vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import ListPager from '@/components/common/ListPager.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePagedList } from '@/composables/usePagedList'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

interface Proxy { IP: string, Desc: string }
const proxies = usePagedList<Proxy>('/api/trustedproxy/list')

const open = ref(false)
const editing = ref<Proxy>()
const form = reactive({ ip: '', desc: '' })
function edit(proxy?: Proxy) {
  editing.value = proxy
  Object.assign(form, { ip: proxy?.IP ?? '', desc: proxy?.Desc ?? '' })
  open.value = true
}
async function change(action: () => Promise<unknown>, message: string) {
  const done = await run(action, message)
  if (done) await proxies.reload()
  return done
}
function submit() {
  const ip = form.ip.trim()
  const desc = form.desc.trim()
  return editing.value
    ? change(() => api.post('/api/trustedproxy/update', { original_ip: editing.value!.IP, new_ip: ip, desc }), 'Trusted proxy updated')
    : change(() => api.post('/api/trustedproxy/add', { ip, desc }), 'Trusted proxy added')
}
async function remove(proxy: Proxy) {
  if (await confirm({ title: `Remove ${proxy.IP}?`, description: 'Connector ignores the forwarded headers of this address from then on.', action: 'Remove' }))
    await change(() => api.post('/api/trustedproxy/remove', { ip: proxy.IP }), 'Trusted proxy removed')
}

const textMode = ref(false)
const text = ref('')
async function editText() {
  await run(async () => {
    // Saving replaces the whole list, so this needs the entries of all pages
    const all = await api.get<Proxy[] | null>('/api/trustedproxy/list') ?? []
    text.value = all.map(proxy => `${proxy.IP}, ${proxy.Desc ?? ''}`).join('\n')
    textMode.value = true
  })
}
async function saveText() {
  if (await change(() => api.post('/api/trustedproxy/bulkUpdate', { csv: text.value }), 'Trusted proxies updated')) textMode.value = false
}
async function reset() {
  if (!await confirm({ title: 'Restore the default list?', description: 'Your own entries are removed.', action: 'Restore defaults' })) return
  if (await change(() => api.post('/api/trustedproxy/reset'), 'Default list restored')) textMode.value = false
}
</script>

<template>
  <PageHeader title="Trusted Proxy" description="Addresses of proxies in front of Connector, such as a CDN. For requests from them, the client address is read from headers such as X-Forwarded-For. Only add proxies you control or trust.">
    <Button v-if="!textMode" @click="edit()"><PlusIcon data-icon="inline-start" /> Add proxy</Button>
  </PageHeader>
  <FlowStrip
    label="Connector reads the real client address from the header"
    :nodes="[
      { icon: GlobeIcon, title: 'Visitor', note: '203.0.113.24' },
      { icon: CloudIcon, title: 'Trusted proxy', note: 'X-Forwarded-For', active: true },
      { icon: WaypointsIcon, title: 'Connector', note: 'sees 203.0.113.24' },
    ]"
  />
  <SectionCard title="Trusted proxies" :description="textMode ? 'One entry per line: address or CIDR, description. Lines that start with # are ignored.' : undefined">
    <template v-if="!textMode" #action><Button variant="info" size="sm" @click="editText">Edit as text</Button></template>
    <TextField v-if="textMode" v-model="text" multiline rows="14" label="Entries" class="font-mono text-xs" spellcheck="false" />
    <template v-else>
      <SearchInput v-model="proxies.search" placeholder="Search trusted proxies" />
      <DataTable :columns="['IP address or CIDR', 'Description', '']" :rows="proxies.rows" :error="proxies.error" :row-key="row => row.IP" :empty="proxies.search ? 'No trusted proxy matches your search' : 'No trusted proxy'">
        <template #default="{ row }">
          <TableCell class="font-mono font-medium">{{ row.IP }}</TableCell>
          <TableCell>{{ row.Desc }}</TableCell>
          <TableCell>
            <div class="flex justify-end gap-1.5">
              <IconButton :icon="PencilIcon" variant="info" label="Edit" @click="edit(row)" />
              <IconButton :icon="Trash2Icon" label="Remove" variant="destructive-soft" @click="remove(row)" />
            </div>
          </TableCell>
        </template>
      </DataTable>
      <ListPager v-model:page="proxies.page" v-model:size="proxies.pageSize" :total="proxies.total" :pages="proxies.pages" />
    </template>
    <template #footer>
      <template v-if="textMode">
        <ActionButton :action="saveText">Save</ActionButton>
        <Button variant="outline" @click="textMode = false">Cancel</Button>
      </template>
      <Button variant="destructive-soft" @click="reset">Restore defaults</Button>
    </template>
  </SectionCard>
  <FormDialog v-model:open="open" :title="editing ? 'Edit trusted proxy' : 'Add trusted proxy'" :submit="submit">
    <TextField v-model="form.ip" label="IP address or CIDR" required placeholder="103.21.244.0/22" />
    <TextField v-model="form.desc" label="Description" placeholder="Cloudflare" />
  </FormDialog>
</template>
