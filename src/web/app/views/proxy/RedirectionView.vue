<script setup lang="ts">
import { PencilIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import ConnectionWire from '@/components/common/ConnectionWire.vue'
import DataTable from '@/components/common/DataTable.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import ListPager from '@/components/common/ListPager.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'
import { Switch } from '@/components/ui/switch'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePagedList } from '@/composables/usePagedList'
import { useSetting } from '@/composables/useSetting'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

interface Rule {
  RedirectURL: string
  TargetURL: string
  ForwardChildpath: boolean
  RequireExactMatch: boolean
  DeviceType: string
  StatusCode: number
  Enabled: boolean
  /** Set if the Domain API manages it, until it is edited here */
  Owner?: string
}
const rules = usePagedList<Rule>('/api/redirect/list')
const { value: regex } = useSetting('/api/redirect/regex', 'enable', false)
const { value: caseSensitive } = useSetting('/api/redirect/case_sensitive', 'enable', false)

const devices = [
  { value: 'all', label: 'All devices' },
  { value: 'desktop', label: 'Desktop and unknown devices' },
  { value: 'mobile', label: 'Mobile devices' },
]
const codes = [{ value: 307, label: '307 Temporary redirect' }, { value: 301, label: '301 Moved permanently' }]

const open = ref(false)
const editing = ref<Rule>()
const form = reactive({ from: '', to: '', forward: true, exact: false, device: 'all', code: 307 })
function edit(rule?: Rule) {
  editing.value = rule
  Object.assign(form, {
    from: rule?.RedirectURL ?? '',
    to: rule?.TargetURL ?? '',
    forward: rule?.ForwardChildpath ?? true,
    exact: rule?.RequireExactMatch ?? false,
    device: rule?.DeviceType || 'all',
    code: rule?.StatusCode ?? 307,
  })
  open.value = true
}
async function change(action: () => Promise<unknown>, message: string) {
  const done = await run(action, message)
  rules.reload()
  return done
}
function submit() {
  const rule = { destUrl: form.to.trim(), forwardChildpath: form.forward, requireExactMatch: form.exact, redirectType: form.code, deviceType: form.device }
  return editing.value
    ? change(() => api.post('/api/redirect/edit', { ...rule, originalRedirectUrl: editing.value!.RedirectURL, newRedirectUrl: form.from.trim() }), 'Redirection updated')
    : change(() => api.post('/api/redirect/add', { ...rule, redirectUrl: form.from.trim() }), 'Redirection added')
}
async function remove(rule: Rule) {
  if (await confirm({ title: 'Delete this redirection?', description: `${rule.RedirectURL} → ${rule.TargetURL}`, action: 'Delete' }))
    await change(() => api.post('/api/redirect/delete', { redirectUrl: rule.RedirectURL }), 'Redirection deleted')
}
const toggle = (rule: Rule, enabled: boolean) => change(() => api.post('/api/redirect/toggle', { redirectUrl: rule.RedirectURL, enabled }), enabled ? 'Redirection enabled' : 'Redirection disabled')
const link = (url: string) => /^https?:/.test(url) ? url : `https://${url}`
</script>

<template>
  <PageHeader title="Redirection" description="Send visitors of a URL to another address.">
    <Button @click="edit()">
      <PlusIcon data-icon="inline-start" /> Add redirection
    </Button>
  </PageHeader>
  <Card>
    <CardContent class="flex min-w-0 flex-col gap-4">
      <SearchInput v-model="rules.search" placeholder="Search redirections" />
      <DataTable :columns="['From', { hidden: 'Direction' }, 'To', 'Status', 'Options', 'On', '']" :rows="rules.rows" :error="rules.error" :row-key="row => row.RedirectURL" :empty="rules.search ? 'No redirection matches your search' : 'No redirection'">
        <template #default="{ row }">
          <TableCell class="max-w-xs break-all whitespace-normal">
            <a :href="link(row.RedirectURL)" target="_blank" rel="noopener" class="font-mono text-[0.8125rem] font-medium hover:underline">{{ row.RedirectURL }}</a>
          </TableCell>
          <TableCell class="w-1/6"><ConnectionWire :state="row.Enabled ? 'ok' : 'off'" /></TableCell>
          <TableCell class="max-w-xs font-mono text-[0.8125rem] break-all whitespace-normal">{{ row.TargetURL }}</TableCell>
          <TableCell>{{ codes.find(code => code.value === row.StatusCode)?.label ?? row.StatusCode }}</TableCell>
          <TableCell>
            <div class="flex flex-wrap gap-1.5">
              <Badge v-if="row.Owner" variant="violet">Domain API</Badge>
              <Badge v-if="row.ForwardChildpath" variant="secondary">Keeps path</Badge>
              <Badge v-if="row.RequireExactMatch" variant="secondary">Exact match</Badge>
              <Badge v-if="row.DeviceType === 'desktop' || row.DeviceType === 'mobile'" variant="secondary">{{ row.DeviceType === 'desktop' ? 'Desktop only' : 'Mobile only' }}</Badge>
            </div>
          </TableCell>
          <TableCell>
            <Switch :model-value="row.Enabled" :aria-label="`Enable ${row.RedirectURL}`" @update:model-value="on => toggle(row, on)" />
          </TableCell>
          <TableCell>
            <div class="flex justify-end gap-1.5">
              <IconButton :icon="PencilIcon" variant="info" label="Edit" @click="edit(row)" />
              <IconButton :icon="Trash2Icon" label="Delete" variant="destructive-soft" @click="remove(row)" />
            </div>
          </TableCell>
        </template>
      </DataTable>
      <ListPager v-model:page="rules.page" v-model:size="rules.pageSize" :total="rules.total" :pages="rules.pages" />
    </CardContent>
  </Card>
  <SectionCard title="Matching">
    <div class="grid items-start gap-5 @2xl:grid-cols-2">
      <SwitchField v-model="regex" label="Regular expressions">
        Noticeably slows down page loads. Supports <a href="https://yourbasic.org/golang/regexp-cheat-sheet/" target="_blank" rel="noopener">Go regular expressions</a>, such as <code>.\.redirect\.example\.com</code>.
      </SwitchField>
      <SwitchField v-model="caseSensitive" label="Case sensitive" />
    </div>
  </SectionCard>

  <FormDialog v-model:open="open" :title="editing ? 'Edit redirection' : 'Add redirection'" :submit="submit">
    <TextField v-model="form.from" label="From" required placeholder="old.example.com/blog" description="Matches every URL that starts with this" @change="form.from = form.from.trim().replace(/^https?:\/\//, '')" />
    <TextField v-model="form.to" label="To" required placeholder="new.example.com/blog/" description="Some destinations need a trailing slash" />
    <SwitchField v-model="form.forward" label="Keep the path" :description="form.forward ? 'old.example.com/blog?post=13 goes to new.example.com/blog?post=13' : 'old.example.com/blog?post=13 goes to new.example.com'" />
    <SwitchField v-model="form.exact" label="Exact match" description="Only redirect exactly this URL" />
    <SelectField v-model="form.device" label="Devices" :options="devices" />
    <SelectField v-model="form.code" label="Status code" :options="codes" />
  </FormDialog>
</template>
