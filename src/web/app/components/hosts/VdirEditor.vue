<script setup lang="ts">
import { GlobeIcon, PencilIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import ConnectionWire from '@/components/common/ConnectionWire.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import IconTile from '@/components/common/IconTile.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { useResource } from '@/composables/useResource'
import { confirm } from '@/composables/useConfirm'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { VirtualDirectory } from '@/lib/proxy'
import TargetFields from './TargetFields.vue'

/** Virtual directories of a host, or of the default site without a host */
const props = defineProps<{ host?: string }>()
const emit = defineEmits<{ changed: [] }>()

const { data: vdirs, error, reload } = useResource(async () =>
  await api.post<VirtualDirectory[] | null>('/api/proxy/vdir/list', props.host ? { type: 'host', ep: props.host } : { type: 'root' }) ?? [])

const statusTexts: Record<number, string> = {
  400: 'Bad Request',
  401: 'Unauthorized',
  403: 'Forbidden',
  404: 'Not Found',
  405: 'Method Not Allowed',
  410: 'Gone',
  418: 'I\'m a teapot',
  429: 'Too Many Requests',
  451: 'Unavailable For Legal Reasons',
  500: 'Internal Server Error',
  502: 'Bad Gateway',
  503: 'Service Unavailable',
}
function blockCode(vdir: VirtualDirectory) {
  return vdir.BlockStatusCode >= 400 && vdir.BlockStatusCode <= 599 ? vdir.BlockStatusCode : 403
}

const open = ref(false)
const editing = ref(false)
const form = reactive({ path: '', mode: 'target', address: '', tls: false, skipVerify: false, status: 403 as number | string })

function edit(vdir?: VirtualDirectory) {
  editing.value = !!vdir
  Object.assign(form, {
    path: vdir?.MatchingPath ?? '',
    mode: vdir?.BlockAccess ? 'block' : 'target',
    address: vdir?.Domain ?? '',
    tls: vdir?.RequireTLS ?? false,
    skipVerify: vdir?.SkipCertValidations ?? false,
    status: vdir ? blockCode(vdir) : 403,
  })
  open.value = true
}

async function change(action: () => Promise<unknown>, message: string) {
  const done = await run(action, message)
  if (done) {
    await reload()
    emit('changed')
  }
  return done
}

function submit() {
  const type = props.host ? 'host' : 'root'
  const rule = {
    type,
    domain: form.address.trim(),
    reqTLS: form.tls,
    skipValid: form.skipVerify,
    blockAccess: form.mode === 'block',
    blockStatusCode: form.status,
  }
  return editing.value
    ? change(() => api.post('/api/proxy/vdir/edit', { ...rule, vdir: form.path, path: props.host ?? '' }), 'Virtual directory updated')
    : change(() => api.post('/api/proxy/vdir/add', { ...rule, path: form.path.trim(), endpoint: props.host ?? 'root' }), 'Virtual directory added')
}

async function remove(vdir: VirtualDirectory) {
  if (!await confirm({ title: `Remove ${vdir.MatchingPath}?`, description: 'Requests to this path go to the upstreams of the host again.', action: 'Remove' })) return
  await change(() => api.post('/api/proxy/vdir/del', { type: props.host ? 'host' : 'root', vdir: vdir.MatchingPath, path: props.host ?? '' }), 'Virtual directory removed')
}
</script>

<template>
  <SectionCard title="Virtual directories" description="Send requests to a path to another server, or block them.">
    <template #action>
      <Button size="sm" @click="edit()">
        <PlusIcon data-icon="inline-start" /> Add path
      </Button>
    </template>
    <Notice v-if="error" kind="error">{{ error }}</Notice>
    <Skeleton v-else-if="!vdirs" class="h-40" />
    <div v-else>
      <div class="flex items-center gap-3">
        <IconTile :icon="GlobeIcon" />
        <div class="min-w-0">
          <p class="text-[0.9375rem] font-semibold wrap-anywhere">{{ host ?? 'Default site' }}</p>
          <p class="text-muted-foreground text-[0.8125rem]">{{ vdirs.length ? `${vdirs.length} ${vdirs.length === 1 ? 'path has its' : 'paths have their'} own destination` : 'No virtual directory' }}</p>
        </div>
      </div>
      <ul class="border-chart-1 ml-5.25 flex flex-col gap-2.5 border-l-2 pt-4 pl-4 sm:pl-6">
        <li class="bg-field flex min-h-15 flex-wrap items-center gap-x-4 gap-y-1 rounded-xl border px-4 py-2.5">
          <span class="font-mono text-[0.9375rem] font-semibold sm:w-36">/</span>
          <span class="text-muted-foreground flex-1">Everything else goes to the {{ host ? 'upstreams of the host' : 'target of the default site' }}</span>
        </li>
        <li v-for="row in vdirs" :key="row.MatchingPath" class="bg-field flex min-h-15 flex-wrap items-center gap-x-4 gap-y-2 rounded-xl border px-4 py-2.5">
          <span class="font-mono text-[0.9375rem] font-semibold wrap-anywhere sm:w-36">{{ row.MatchingPath }}</span>
          <ConnectionWire class="flex-1" :state="row.BlockAccess ? 'error' : 'ok'" />
          <div class="flex flex-wrap items-center gap-2 sm:w-64">
            <Badge v-if="row.BlockAccess" variant="destructive">Blocked, {{ blockCode(row) }} {{ statusTexts[blockCode(row)] }}</Badge>
            <template v-else>
              <span class="font-mono text-[0.8125rem] wrap-anywhere">{{ row.Domain }}</span>
              <Badge v-if="row.RequireTLS" :variant="row.SkipCertValidations ? 'warning' : 'success'">{{ row.SkipCertValidations ? 'TLS, not verified' : 'TLS' }}</Badge>
            </template>
          </div>
          <div class="ml-auto flex">
            <IconButton :icon="PencilIcon" :label="`Edit ${row.MatchingPath}`" @click="edit(row)" />
            <IconButton :icon="Trash2Icon" :label="`Remove ${row.MatchingPath}`" destructive @click="remove(row)" />
          </div>
        </li>
      </ul>
    </div>

    <FormDialog v-model:open="open" :title="editing ? `Edit ${form.path}` : 'Add virtual directory'" :action="editing ? 'Save' : 'Add path'" :submit="submit">
      <TextField v-if="!editing" v-model="form.path" label="Path prefix" placeholder="/mysite/" class="font-mono" required description="/mysite/ matches every request to that path and below it" />
      <SelectField v-model="form.mode" label="Action" :options="[{ value: 'target', label: 'Send to another server' }, { value: 'block', label: 'Block access' }]" />
      <TargetFields v-if="form.mode === 'target'" v-model:address="form.address" v-model:tls="form.tls" v-model:skip-verify="form.skipVerify" />
      <TextField v-else v-model="form.status" type="number" min="400" max="599" required label="Status code">
        From 400 to 599, such as 403 Forbidden or 404 Not Found. The page can be changed in
        <RouterLink to="/error-pages">Error Pages</RouterLink>.
      </TextField>
    </FormDialog>
  </SectionCard>
</template>
