<script setup lang="ts">
import { FileCodeIcon, PencilIcon, PlusIcon, TextCursorInputIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref, shallowRef, useTemplateRef } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import TextField from '@/components/common/TextField.vue'
import TemplateEditor from '@/components/settings/TemplateEditor.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { formatBytes } from '@/lib/format'
import { statusLabel, statusTexts } from '@/lib/stats'

interface Template { Name: string, StatusCode: number, UsedBy: string[] | null, Size: number, ModTime: number }
interface Situation { ID: string, Name: string, Description: string, StatusCode: number, LegacyTemplate: string, Assigned: string, Effective: string }

const base = '/api/errorpage'
const { data: situations, error: situationsError, reload: reloadSituations } = useResource(async () => await api.get<Situation[] | null>(`${base}/actions/list`) ?? [])
const { data: templates, error: templatesError, reload: reloadTemplates } = useResource(async () => await api.get<Template[] | null>(`${base}/templates/list`) ?? [])
const { data: builtin } = useResource(async () => await api.get<{ ID: string, Name: string }[] | null>(`${base}/builtin`) ?? [])
const reload = () => Promise.all([reloadSituations(), reloadTemplates()])

async function assign(situation: Situation, template: string) {
  await run(() => api.post(`${base}/actions/assign`, { action: situation.ID, template }), 'Assignment updated')
  await reload()
}
function defaults(situation: Situation) {
  const byCode = situation.StatusCode > 0 ? `${situation.StatusCode}.html` : '<code>.html'
  return [situation.LegacyTemplate, byCode, 'built-in page'].filter(Boolean).join(', then ')
}
function serving(situation: Situation) {
  if (!situation.StatusCode && !situation.Assigned) return 'Page of the status code, or built-in page'
  return situation.Effective || 'Built-in page'
}

const editor = useTemplateRef('editor')
const editing = shallowRef<{ name: string, content: string }>()
async function edit(name: string) {
  if (editing.value?.name === name || (editor.value && !await editor.value.mayLeave())) return
  await run(async () => {
    editing.value = await api.get<{ name: string, content: string }>(`${base}/templates/read`, { name })
  })
}

const createOpen = ref(false)
const form = reactive({ type: 'code', code: '404', name: '', from: 'generic' })
const codes = Object.keys(statusTexts).filter(code => Number(code) >= 400 && !['444', '520', '522', '523', '524', '525', '526', '527', '530'].includes(code))
const checkName = (name: string) => {
  if (!/^[a-z\d][\w.-]*$/i.test(name) || name.includes('..')) throw new Error('The name can only have letters, numbers, dashes, underscores and dots')
}
async function create() {
  let created = ''
  const done = await run(async () => {
    const name = form.type === 'code' ? `${form.code}.html` : form.name.trim()
    checkName(name)
    const content = form.from ? (await api.get<{ content: string }>(`${base}/builtin`, { id: form.from })).content : ''
    created = await api.post<string>(`${base}/templates/save`, { name, content, create: true })
  }, 'Template created')
  if (done) {
    form.name = ''
    reload()
    edit(created)
  }
  return done
}

const renameOpen = ref(false)
const rename = reactive({ from: '', to: '' })
function openRename(name: string) {
  Object.assign(rename, { from: name, to: name })
  renameOpen.value = true
}
async function submitRename() {
  const done = await run(async () => {
    checkName(rename.to.trim())
    // The name is part of the editor, so close it first
    if (editing.value?.name === rename.from) {
      if (editor.value && !await editor.value.mayLeave()) throw new Error('The template was not renamed')
      editing.value = undefined
    }
    await api.post(`${base}/templates/rename`, { name: rename.from, newName: rename.to.trim() })
  }, 'Template renamed')
  if (done) reload()
  return done
}
async function remove(template: Template) {
  if (!await confirm({ title: `Delete ${template.Name}?`, description: template.UsedBy?.length ? `Used by: ${template.UsedBy.join(', ')}. This cannot be undone.` : 'This cannot be undone.', action: 'Delete template' })) return
  if (!await run(() => api.post(`${base}/templates/delete`, { name: template.Name }), 'Template deleted')) return
  if (editing.value?.name === template.Name) editing.value = undefined
  reload()
}
</script>

<template>
  <PageHeader title="Error pages" description="Shown when Connector itself rejects a request or cannot reach the upstream. Changes apply at once.">
    <Button @click="createOpen = true"><PlusIcon data-icon="inline-start" /> Add template</Button>
  </PageHeader>
  <SectionCard title="Templates" description="Stored in the templates folder of the static web server. A template with the name of a status code, such as 404.html, serves all errors with that code unless another one is assigned below.">
    <Notice v-if="templatesError" kind="error">{{ templatesError }}</Notice>
    <Skeleton v-else-if="!templates" class="h-48" />
    <p v-else-if="!templates.length" class="text-muted-foreground py-6 text-center">No template. The built-in pages are served.</p>
    <ul v-else class="grid gap-5 @md:grid-cols-2 @3xl:grid-cols-3 @6xl:grid-cols-4">
      <li v-for="row in templates" :key="row.Name" class="flex min-w-0 flex-col overflow-hidden rounded-xl border">
        <button type="button" class="ink focus-visible:ring-ring flex h-28 items-center justify-center outline-none focus-visible:ring-2 focus-visible:ring-inset" :aria-label="`Edit ${row.Name}`" @click="edit(row.Name)">
          <span v-if="row.StatusCode" class="text-4xl font-semibold tracking-tight">{{ row.StatusCode }}</span>
          <FileCodeIcon v-else class="text-primary size-9" :stroke-width="1.6" />
        </button>
        <div class="flex flex-1 flex-col gap-2 p-4">
          <div class="flex flex-wrap items-center justify-between gap-2"><h3 class="font-mono text-[0.8125rem] font-semibold break-all">{{ row.Name }}</h3><Badge v-if="!row.StatusCode" variant="violet">Custom</Badge></div>
          <p :class="{ 'text-muted-foreground': !row.UsedBy?.length }">{{ row.UsedBy?.join(', ') || 'Not in use' }}</p>
          <div class="mt-auto flex items-center justify-between gap-2">
            <p class="text-muted-foreground text-xs">{{ formatBytes(row.Size) }}, {{ new Date(row.ModTime * 1000).toLocaleDateString() }}</p>
            <div class="flex shrink-0 gap-1.5">
              <IconButton :icon="PencilIcon" variant="info" :label="`Edit ${row.Name}`" @click="edit(row.Name)" />
              <IconButton :icon="TextCursorInputIcon" variant="info" :label="`Rename ${row.Name}`" @click="openRename(row.Name)" />
              <IconButton :icon="Trash2Icon" :label="`Delete ${row.Name}`" variant="destructive-soft" @click="remove(row)" />
            </div>
          </div>
        </div>
      </li>
    </ul>
  </SectionCard>
  <TemplateEditor v-if="editing" ref="editor" :key="editing.name" v-bind="editing" @saved="reload" @close="editing = undefined" />
  <SectionCard title="Assignments" description="The template for each situation">
    <DataTable :columns="['Situation', 'Status', 'Template', 'Served now']" :rows="situations" :error="situationsError" :row-key="row => row.ID">
      <template #default="{ row }">
        <TableCell class="min-w-48 whitespace-normal"><p class="font-semibold">{{ row.Name }}</p><p class="text-muted-foreground text-[0.8125rem]">{{ row.Description }}</p></TableCell>
        <TableCell>{{ row.StatusCode || 'Set by the rule' }}</TableCell>
        <TableCell>
          <NativeSelect :model-value="row.Assigned" :aria-label="`Template for ${row.Name}`" @update:model-value="value => assign(row, String(value))">
            <NativeSelectOption value="">Default</NativeSelectOption>
            <NativeSelectOption value="@builtin">Built-in page</NativeSelectOption>
            <NativeSelectOption v-for="template in templates" :key="template.Name" :value="template.Name">{{ template.Name }}</NativeSelectOption>
            <NativeSelectOption v-if="row.Assigned && row.Assigned !== '@builtin' && templates && !templates.some(t => t.Name === row.Assigned)" :value="row.Assigned">{{ row.Assigned }} (missing)</NativeSelectOption>
          </NativeSelect>
          <p class="text-muted-foreground mt-1 text-xs">Default: {{ defaults(row) }}</p>
        </TableCell>
        <TableCell class="whitespace-normal">{{ serving(row) }}</TableCell>
      </template>
    </DataTable>
  </SectionCard>

  <FormDialog v-model:open="createOpen" title="Add template" :submit="create">
    <SelectField v-model="form.type" label="Type" :options="[{ value: 'code', label: 'For a status code' }, { value: 'custom', label: 'With its own name' }]" />
    <SelectField v-if="form.type === 'code'" v-model="form.code" label="Status code" :options="codes.map(code => ({ value: code, label: statusLabel(code) }))" />
    <TextField v-else v-model="form.name" label="Name" required placeholder="maintenance" description="Connector adds .html. Assign the template to a situation afterwards." />
    <SelectField v-model="form.from" label="Start from" :options="[...(builtin ?? []).map(page => ({ value: page.ID, label: `Built-in: ${page.Name}` })), { value: '', label: 'Empty template' }]" />
  </FormDialog>
  <FormDialog v-model:open="renameOpen" title="Rename template" :submit="submitRename">
    <TextField v-model="rename.to" label="Name" required />
  </FormDialog>
</template>
