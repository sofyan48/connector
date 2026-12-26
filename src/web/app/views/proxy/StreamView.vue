<script setup lang="ts">
import { PencilIcon, PlayIcon, PlusIcon, SquareIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import { toast } from 'vue-sonner'
import ConnectionWire from '@/components/common/ConnectionWire.vue'
import DataTable from '@/components/common/DataTable.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import ListPager from '@/components/common/ListPager.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePagedList } from '@/composables/usePagedList'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { AccessRule } from '@/lib/proxy'

interface StreamRule {
  UUID: string
  Name: string
  Running: boolean
  ListeningAddress: string
  ProxyTargetAddr: string
  UseTCP: boolean
  UseUDP: boolean
  ProxyProtocolVersion: number
  EnableLogging: boolean
  Timeout: number
  AccessRuleUUID: string
}

const base = '/api/streamprox/config'
const rules = usePagedList<StreamRule>(`${base}/list`)
const { data: accessRules } = useResource(() => api.get<AccessRule[]>('/api/access/list'))

const open = ref(false)
const editing = ref<StreamRule>()
const form = reactive({
  name: '',
  listenAddr: '',
  proxyAddr: '',
  useTCP: true,
  useUDP: false,
  proxyProtocolVersion: 0,
  enableLogging: false,
  timeout: 10 as number | string,
  accessRuleUUID: 'default',
})
function edit(rule?: StreamRule) {
  editing.value = rule
  Object.assign(form, {
    name: rule?.Name ?? '',
    listenAddr: rule?.ListeningAddress ?? '',
    proxyAddr: rule?.ProxyTargetAddr ?? '',
    useTCP: rule?.UseTCP ?? true,
    useUDP: rule?.UseUDP ?? false,
    proxyProtocolVersion: rule?.ProxyProtocolVersion ?? 0,
    enableLogging: rule?.EnableLogging ?? false,
    timeout: rule?.Timeout ?? 10,
    accessRuleUUID: rule?.AccessRuleUUID || 'default',
  })
  open.value = true
}
async function change(action: () => Promise<unknown>, message: string) {
  const done = await run(action, message)
  rules.reload()
  return done
}
async function submit() {
  if (!form.useTCP && !form.useUDP) {
    toast.error('Select TCP, UDP or both')
    return false
  }
  const rule = { ...form, name: form.name.trim(), listenAddr: form.listenAddr.trim(), proxyAddr: form.proxyAddr.trim() }
  return editing.value
    ? change(() => api.post(`${base}/edit`, { ...rule, uuid: editing.value!.UUID }), 'Stream proxy updated')
    : change(() => api.post(`${base}/add`, rule), 'Stream proxy added')
}
const toggle = (rule: StreamRule) => change(() => api.post(`${base}/${rule.Running ? 'stop' : 'start'}`, { uuid: rule.UUID }), rule.Running ? 'Stream proxy stopped' : 'Stream proxy started')
async function remove(rule: StreamRule) {
  if (await confirm({ title: `Delete ${rule.Name}?`, description: `${rule.ListeningAddress} is not forwarded to ${rule.ProxyTargetAddr} anymore.`, action: 'Delete' }))
    await change(() => api.post(`${base}/delete`, { uuid: rule.UUID }), 'Stream proxy deleted')
}
</script>

<template>
  <PageHeader title="Stream Proxy" description="Forward TCP and UDP traffic of a port to another server.">
    <Button @click="edit()">
      <PlusIcon data-icon="inline-start" /> Add stream proxy
    </Button>
  </PageHeader>
  <Card>
    <CardContent class="flex min-w-0 flex-col gap-4">
      <SearchInput v-model="rules.search" placeholder="Search stream proxies" />
      <DataTable :columns="['Name', 'Listens on', { hidden: 'Direction' }, 'Target', 'Mode', 'Timeout', 'Logging', '']" :rows="rules.rows" :error="rules.error" :row-key="row => row.UUID" :empty="rules.search ? 'No stream proxy matches your search' : 'No stream proxy'">
        <template #default="{ row }">
          <TableCell>
            <p class="font-semibold">{{ row.Name }}</p>
            <p class="text-muted-foreground text-[0.8125rem]">{{ row.Running ? 'Running' : 'Stopped' }}</p>
          </TableCell>
          <TableCell class="font-mono font-medium">{{ row.ListeningAddress }}</TableCell>
          <TableCell class="w-1/5"><ConnectionWire :state="row.Running ? 'ok' : 'off'" /></TableCell>
          <TableCell class="font-mono text-[0.8125rem]">{{ row.ProxyTargetAddr }}</TableCell>
          <TableCell>
            <div class="flex flex-wrap gap-1.5">
              <Badge v-if="row.UseTCP" variant="info">TCP</Badge>
              <Badge v-if="row.UseUDP" variant="violet">UDP</Badge>
              <Badge v-if="row.ProxyProtocolVersion" variant="secondary">PROXY v{{ row.ProxyProtocolVersion }}</Badge>
            </div>
          </TableCell>
          <TableCell>{{ row.Timeout }} s</TableCell>
          <TableCell>{{ row.EnableLogging ? 'On' : 'Off' }}</TableCell>
          <TableCell>
            <div class="flex justify-end">
              <IconButton :icon="row.Running ? SquareIcon : PlayIcon" :label="row.Running ? 'Stop' : 'Start'" @click="toggle(row)" />
              <IconButton :icon="PencilIcon" label="Edit" @click="edit(row)" />
              <IconButton :icon="Trash2Icon" label="Delete" destructive @click="remove(row)" />
            </div>
          </TableCell>
        </template>
      </DataTable>
      <ListPager v-model:page="rules.page" v-model:size="rules.pageSize" :total="rules.total" :pages="rules.pages" />
    </CardContent>
  </Card>

  <FormDialog v-model:open="open" :title="editing ? 'Edit stream proxy' : 'Add stream proxy'" :action="editing ? 'Save' : 'Add'" :submit="submit">
    <TextField v-model="form.name" label="Name" required placeholder="Minecraft server" />
    <TextField v-model="form.listenAddr" label="Listen on" required placeholder=":25565" description="Such as :25565 or 127.0.0.1:25565. With Docker, also expose this port." />
    <TextField v-model="form.proxyAddr" label="Target" required placeholder="192.168.1.100:25565" />
    <SwitchField v-model="form.useTCP" label="Forward TCP" />
    <SwitchField v-model="form.useUDP" label="Forward UDP" />
    <TextField v-model="form.timeout" type="number" min="0" required label="Connection timeout (seconds)" />
    <SelectField v-model="form.proxyProtocolVersion" label="PROXY protocol" :options="[{ value: 0, label: 'Off' }, { value: 1, label: 'Version 1' }, { value: 2, label: 'Version 2' }]" />
    <Notice v-if="form.proxyProtocolVersion === 1 && form.useUDP" kind="warning">
      Version 1 does not support UDP, so UDP packets are sent without the header.
    </Notice>
    <SelectField v-model="form.accessRuleUUID" label="Access rule" :options="(accessRules ?? [{ ID: 'default', Name: 'Default' }]).map(rule => ({ value: rule.ID, label: rule.Name }))" description="Blacklist and whitelist for these connections. Default is used if the rule is removed." />
    <SwitchField v-model="form.enableLogging" label="Logging" description="Log connections and errors" />
  </FormDialog>
</template>
