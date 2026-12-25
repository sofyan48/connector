<script setup lang="ts">
import { PencilIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { computed, reactive, ref } from 'vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import DataTable from '@/components/common/DataTable.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { ProxyHost, Upstream } from '@/lib/proxy'
import TargetFields from './TargetFields.vue'

const props = defineProps<{ host: ProxyHost }>()
const emit = defineEmits<{ changed: [] }>()

const upstreams = computed(() => [
  ...(props.host.ActiveOrigins ?? []).map(upstream => ({ upstream, active: true })),
  ...(props.host.InactiveOrigins ?? []).map(upstream => ({ upstream, active: false })),
])

const open = ref(false)
const editing = ref<Upstream>()
const form = reactive({
  address: '',
  tls: false,
  skipVerify: false,
  skipOriginCheck: true,
  active: true,
  weight: 1 as number | string,
  maxConn: 0 as number | string,
  timeout: 0 as number | string,
  disableKeepAlive: false,
})

function edit(upstream?: Upstream, active = true) {
  editing.value = upstream
  Object.assign(form, {
    address: upstream?.OriginIpOrDomain ?? '',
    tls: upstream?.RequireTLS ?? false,
    skipVerify: upstream?.SkipCertValidations ?? false,
    skipOriginCheck: upstream?.SkipWebSocketOriginCheck ?? true,
    active,
    weight: upstream?.Weight ?? 1,
    maxConn: upstream?.MaxConn ?? 0,
    timeout: (upstream?.RespTimeout ?? 0) / 1000,
    disableKeepAlive: upstream?.DisableKeepAlive ?? false,
  })
  open.value = true
}

const ep = () => props.host.RootOrMatchingDomain

async function change(action: () => Promise<unknown>, message: string) {
  const done = await run(action, message)
  // Also after an error, as the switches would show the wrong state
  emit('changed')
  return done
}

function update(upstream: Upstream, active: boolean, changes: Partial<Upstream> = {}) {
  return api.post('/api/proxy/upstream/update', {
    ep: ep(),
    origin: upstream.OriginIpOrDomain,
    payload: JSON.stringify({ ...upstream, ...changes }),
    active,
  })
}

function submit() {
  const maxConn = Math.max(Math.trunc(Number(form.maxConn)) || 0, 0)
  const timeout = Math.max(Math.trunc(Number(form.timeout)) || 0, 0) * 1000
  const upstream = editing.value
  if (!upstream) {
    return change(() => api.post('/api/proxy/upstream/add', {
      ep: ep(),
      origin: form.address.trim(),
      tls: form.tls,
      tlsval: form.skipVerify,
      bpwsorg: form.skipOriginCheck,
      active: form.active,
      maxconn: maxConn,
      respt: timeout,
      nokeepalive: form.disableKeepAlive,
    }), 'Upstream added')
  }
  return change(() => update(upstream, form.active, {
    OriginIpOrDomain: form.address.trim(),
    RequireTLS: form.tls,
    SkipCertValidations: form.skipVerify,
    SkipWebSocketOriginCheck: form.skipOriginCheck,
    Weight: Math.max(Math.trunc(Number(form.weight)) || 0, 0),
    MaxConn: maxConn,
    RespTimeout: timeout,
    DisableKeepAlive: form.disableKeepAlive,
  }), 'Upstream updated')
}

function setWeight(upstream: Upstream, weight: number) {
  return change(() => api.post('/api/proxy/upstream/setPriority', { ep: ep(), origin: upstream.OriginIpOrDomain, weight }), 'Weight updated')
}

async function remove(upstream: Upstream) {
  if (!await confirm({ title: `Remove ${upstream.OriginIpOrDomain}?`, description: 'The host stops sending requests to this upstream.', action: 'Remove upstream' })) return
  await change(() => api.post('/api/proxy/upstream/remove', { ep: ep(), origin: upstream.OriginIpOrDomain }), 'Upstream removed')
}
</script>

<template>
  <SectionCard title="Upstreams" description="Requests are spread by weight. An upstream with weight 0 is only used as fallback.">
    <template #action>
      <Button size="sm" @click="edit()">
        <PlusIcon data-icon="inline-start" /> Add upstream
      </Button>
    </template>
    <DataTable :columns="['On', 'Address', 'Weight', '']" :rows="upstreams" :row-key="row => row.upstream.OriginIpOrDomain" empty="No upstream. Requests to this host get error 521.">
      <template #default="{ row: { upstream, active } }">
        <TableCell>
          <Switch :model-value="active" :aria-label="`Use ${upstream.OriginIpOrDomain}`" @update:model-value="on => change(() => update(upstream, on), on ? 'Upstream enabled' : 'Upstream disabled')" />
        </TableCell>
        <TableCell>
          <div class="flex flex-wrap items-center gap-2">
            <a :href="`${upstream.RequireTLS ? 'https' : 'http'}://${upstream.OriginIpOrDomain}`" target="_blank" rel="noopener" class="font-medium hover:underline">{{ upstream.OriginIpOrDomain }}</a>
            <Badge v-if="upstream.RequireTLS" variant="secondary">{{ upstream.SkipCertValidations ? 'TLS, not verified' : 'TLS' }}</Badge>
            <Badge v-if="active && upstream.Weight === 0" variant="outline">Fallback</Badge>
          </div>
        </TableCell>
        <TableCell>
          <div class="flex items-center gap-1">
            <Button variant="outline" size="icon-xs" aria-label="Reduce weight" :disabled="upstream.Weight <= 0 || upstreams.length < 2" @click="setWeight(upstream, upstream.Weight - 1)">−</Button>
            <span class="w-8 text-center tabular-nums">{{ upstream.Weight }}</span>
            <Button variant="outline" size="icon-xs" aria-label="Increase weight" @click="setWeight(upstream, upstream.Weight + 1)">+</Button>
          </div>
        </TableCell>
        <TableCell>
          <div class="flex justify-end">
            <IconButton :icon="PencilIcon" label="Edit" @click="edit(upstream, active)" />
            <IconButton :icon="Trash2Icon" label="Remove" destructive @click="remove(upstream)" />
          </div>
        </TableCell>
      </template>
    </DataTable>

    <FormDialog v-model:open="open" :title="editing ? 'Edit upstream' : 'Add upstream'" :action="editing ? 'Save' : 'Add upstream'" :submit="submit">
      <TargetFields v-model:address="form.address" v-model:tls="form.tls" v-model:skip-verify="form.skipVerify" />
      <SwitchField v-model="form.active" label="Active" description="Use this upstream for load balancing" />
      <SwitchField v-model="form.skipOriginCheck" label="Allow cross-origin WebSockets" description="Skip the origin check of WebSocket requests" />
      <TextField v-if="editing" v-model="form.weight" type="number" min="0" label="Weight" description="0 makes this upstream a fallback" />
      <TextField v-model="form.maxConn" type="number" min="0" label="Max idle connections" description="Connections kept open for reuse, not a limit on requests. 0 is automatic." />
      <TextField v-model="form.timeout" type="number" min="0" label="Response timeout (seconds)" description="Longest wait for the response headers. 0 uses the default." />
      <SwitchField v-model="form.disableKeepAlive" label="Disable keep-alive" description="Open a new connection for every request, for servers that close it after each response" />
    </FormDialog>
  </SectionCard>
</template>
