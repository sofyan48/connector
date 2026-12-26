<script setup lang="ts">
import { PlusIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { TableCell } from '@/components/ui/table'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

const props = defineProps<{ domain: string }>()
const base = '/api/proxy/header'
const domain = props.domain

interface Header { Direction: number, Key: string, Value: string, IsRemove: boolean }
const { data: headers, error, reload } = useResource(async () => await api.get<Header[] | null>(`${base}/list`, { type: 'host', domain }) ?? [])
const open = ref(false)
const form = reactive({ type: 'add', direction: 'toOrigin', name: '', value: '' })
function add() {
  Object.assign(form, { type: 'add', direction: 'toOrigin', name: '', value: '' })
  open.value = true
}
async function submit() {
  const done = await run(() => api.post(`${base}/add`, { ...form, domain, name: form.name.trim(), value: form.type === 'add' ? form.value.trim() : '' }), 'Header rule added')
  if (done) reload()
  return done
}
async function remove(name: string) {
  if (await run(() => api.post(`${base}/remove`, { domain, name }), 'Header rule removed')) reload()
}

const hostname = ref('')
const settings = reactive({ hsts: false, hopByHop: false, userAgent: false, webSocket: false })
const { data: loaded, error: settingsError } = useResource(async () => {
  const load = <T>(path: string) => api.get<T>(`${base}/${path}`, { domain })
  const [host, hsts, hopByHop, userAgent, webSocket] = await Promise.all([
    load<string>('handleHostOverwrite'),
    load<number>('handleHSTS'),
    load<boolean>('handleHopByHop'),
    load<boolean>('handleUserAgent'),
    load<boolean>('handleWsHeaderBehavior'),
  ])
  hostname.value = host
  Object.assign(settings, { hsts: hsts > 0, hopByHop, userAgent, webSocket })
  return true
})
type Setting = keyof typeof settings
async function set(key: Setting, path: string, params: Record<string, string | number | boolean>) {
  if (!await run(() => api.post(`${base}/${path}`, { domain, ...params }), 'Header settings updated')) settings[key] = !settings[key]
}
const saveHostname = () => run(() => api.post(`${base}/handleHostOverwrite`, { domain, hostname: hostname.value.trim() }), 'Host header updated')

// Features that browsers do not support yet or that are not part of the standard
const experimental = new Set(['clipboard-read', 'clipboard-write', 'gamepad', 'speaker-selection', 'conversion-measurement', 'focus-without-user-activation', 'hid', 'idle-detection', 'interest-cohort', 'serial', 'sync-script', 'trust-token-redemption', 'unload', 'window-placement', 'vertical-scroll'])
const policyEnabled = ref(false)
const policy = ref<Record<string, string>>({})
const { error: policyError } = useResource(async () => {
  const data = await api.get<{ PPEnabled: boolean, CurrentPolicy: Record<string, string[] | null> }>(`${base}/handlePermissionPolicy`, { domain })
  policyEnabled.value = data.PPEnabled
  policy.value = Object.fromEntries(Object.entries(data.CurrentPolicy).map(([key, value]) => [key, !value?.length ? 'off' : value[0] === 'self' ? 'self' : 'all']))
  return true
})
async function togglePolicy(enable?: boolean) {
  if (!await run(() => api.post(`${base}/handlePermissionPolicy`, { domain, enable: !!enable }), `Permission policy ${enable ? 'enabled' : 'disabled'}`)) policyEnabled.value = !enable
}
function savePolicy() {
  const values: Record<string, string[]> = { off: [], self: ['self'], all: ['*'] }
  const pp = Object.fromEntries(Object.entries(policy.value).map(([key, value]) => [key, values[value]]))
  return run(() => api.put(`${base}/handlePermissionPolicy`, { domain, pp: JSON.stringify(pp) }), 'Permission policy updated')
}
</script>

<template>
  <Columns>
    <SectionCard title="Custom headers" description="Add or remove headers of requests to the upstream and of responses to the client.">
      <template #action>
        <Button size="sm" @click="add">
          <PlusIcon data-icon="inline-start" /> Add rule
        </Button>
      </template>
      <DataTable :columns="['Header', 'Value', 'Applies to', '']" :rows="headers" :error="error" empty="No header rule">
        <template #default="{ row }">
          <TableCell class="font-mono">{{ row.Key }}</TableCell>
          <TableCell class="max-w-sm break-all whitespace-normal">
            <Badge v-if="row.IsRemove" variant="destructive">Removed</Badge>
            <template v-else>{{ row.Value }}</template>
          </TableCell>
          <TableCell>{{ row.Direction === 0 ? 'Requests to the upstream' : 'Responses to the client' }}</TableCell>
          <TableCell>
            <IconButton :icon="Trash2Icon" label="Remove" destructive @click="remove(row.Key)" />
          </TableCell>
        </template>
      </DataTable>
      <FormDialog v-model:open="open" title="Add header rule" action="Add rule" :submit="submit">
        <SelectField v-model="form.type" label="Action" :options="[{ value: 'add', label: 'Add or replace a header' }, { value: 'remove', label: 'Remove a header' }]" />
        <SelectField v-model="form.direction" label="Applies to" :options="[{ value: 'toOrigin', label: 'Requests to the upstream' }, { value: 'toClient', label: 'Responses to the client' }]" />
        <TextField v-model="form.name" label="Header" required placeholder="X-Custom-Header" description="Not case sensitive" />
        <TextField v-if="form.type === 'add'" v-model="form.value" label="Value" required placeholder="value1,value2" />
      </FormDialog>
    </SectionCard>

    <SectionCard title="Header rewriting" :description="settingsError || undefined">
      <template v-if="loaded">
        <form class="flex items-end gap-2" @submit.prevent="saveHostname">
          <TextField v-model="hostname" label="Host header" placeholder="Automatic" />
          <Button type="submit" variant="outline">Save</Button>
        </form>
        <p class="text-muted-foreground -mt-3 text-sm">
          Leave empty for automatic. For HTTPS upstreams this name is also used for SNI and to verify the certificate. Set it if the certificate does not cover the address of the upstream, such as a Docker service name.
        </p>
        <SwitchField v-model="settings.hsts" label="HSTS" description="Browsers only use HTTPS for this site from then on. Ignored on plain HTTP." @update:model-value="on => set('hsts', 'handleHSTS', { maxage: on ? 31536000 : 0 })" />
        <SwitchField v-model="settings.hopByHop" label="Remove hop-by-hop headers" description="Such as Connection and Keep-Alive. Recommended." @update:model-value="on => set('hopByHop', 'handleHopByHop', { removeHopByHop: !!on })" />
        <SwitchField v-model="settings.userAgent" label="Remove the User-Agent of responses" description="Recommended" @update:model-value="on => set('userAgent', 'handleUserAgent', { removeUserAgent: !!on })" />
        <SwitchField v-model="settings.webSocket" label="Custom headers on WebSockets" description="Required by some projects, such as MeshCentral. Off by default." @update:model-value="on => set('webSocket', 'handleWsHeaderBehavior', { enable: !!on })" />
      </template>
    </SectionCard>
  </Columns>

  <SectionCard title="Permission policy" description="Declare which browser features this site can use.">
    <p v-if="policyError" class="text-destructive text-sm">{{ policyError }}</p>
    <SwitchField v-else v-model="policyEnabled" label="Send the Permissions-Policy header" @update:model-value="togglePolicy" />
    <div v-if="policyEnabled" class="grid gap-x-6 gap-y-2 sm:grid-cols-2 lg:grid-cols-3">
      <label v-for="(_, key) in policy" :key="key" class="flex items-center justify-between gap-2 text-sm">
        <span :class="{ 'text-muted-foreground': experimental.has(key.replaceAll('_', '-')) }">{{ key.replaceAll('_', '-') }}</span>
        <NativeSelect v-model="policy[key]" size="sm">
          <NativeSelectOption value="all">All sites</NativeSelectOption>
          <NativeSelectOption value="self">This site</NativeSelectOption>
          <NativeSelectOption value="off">Off</NativeSelectOption>
        </NativeSelect>
      </label>
    </div>
    <template v-if="policyEnabled" #footer>
      <ActionButton variant="outline" :action="savePolicy">Save permission policy</ActionButton>
      <p class="text-muted-foreground text-sm">Grey features are not part of the standard.</p>
    </template>
  </SectionCard>
</template>
