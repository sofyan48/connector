<script setup lang="ts">
import { PlusIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import Notice from '@/components/common/Notice.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

/** Requests that skip Basic Auth or Connector Auth */
const props = defineProps<{ host: string, method: 'basic' | 'zorxauth' }>()

interface Rule {
  RuleType: number
  PathPrefix?: string
  CaseInsensitive?: boolean
  PathPattern?: string
  IsRegex?: boolean
  CIDR: string
  UseTrustedProxy: boolean
}

const zorxauth = props.method === 'zorxauth'
const base = zorxauth ? '/api/proxy/auth/zorxauth/exceptions' : '/api/proxy/auth/exceptions'
const { data: rules, error, reload } = useResource(async () => await api.get<Rule[] | null>(`${base}/list`, { ptype: 'host', ep: props.host }) ?? [])

const open = ref(false)
const form = reactive({ type: 0, path: '', regex: false, caseSensitive: true, cidr: '', trustProxy: false })

function add() {
  Object.assign(form, { type: 0, path: '', regex: false, caseSensitive: true, cidr: '', trustProxy: false })
  open.value = true
}

async function submit() {
  const path = zorxauth
    ? { pattern: form.path.trim(), isRegex: form.regex }
    : { prefix: form.path.trim(), caseinsensitive: !form.caseSensitive }
  const done = await run(() => api.post(`${base}/add`, {
    ep: props.host,
    type: form.type,
    ...(form.type === 0 ? path : { cidr: form.cidr.trim(), trustproxy: form.trustProxy }),
  }), 'Exception added')
  if (done) reload()
  return done
}

async function remove(rule: Rule) {
  const path = zorxauth ? { pattern: rule.PathPattern, isRegex: rule.IsRegex } : { prefix: rule.PathPrefix }
  if (await run(() => api.post(`${base}/delete`, { ep: props.host, type: rule.RuleType, ...(rule.RuleType === 0 ? path : { cidr: rule.CIDR }) }), 'Exception removed')) reload()
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <DataTable :columns="['Skips login', 'Options', '']" :rows="rules" :error="error" empty="No exception. Every request has to log in.">
      <template #default="{ row }">
        <TableCell>
          <code>{{ row.RuleType === 0 ? row.PathPrefix || row.PathPattern : row.CIDR }}</code>
        </TableCell>
        <TableCell>
          <div class="flex flex-wrap gap-1">
            <Badge variant="outline">{{ row.RuleType === 0 ? 'Path' : 'IP / CIDR' }}</Badge>
            <Badge v-if="row.IsRegex" variant="outline">Regex</Badge>
            <Badge v-if="row.CaseInsensitive" variant="outline">Any letter case</Badge>
            <Badge v-if="row.UseTrustedProxy" variant="warning">Trusts proxy headers</Badge>
          </div>
        </TableCell>
        <TableCell>
          <IconButton :icon="Trash2Icon" label="Remove" destructive @click="remove(row)" />
        </TableCell>
      </template>
    </DataTable>
    <Button type="button" variant="outline" size="sm" class="self-start" @click="add">
      <PlusIcon data-icon="inline-start" /> Add exception
    </Button>

    <FormDialog v-model:open="open" title="Add exception" description="Matching requests do not have to log in, for example for a public API." action="Add exception" :submit="submit">
      <SelectField v-model="form.type" label="Type" :options="[{ value: 0, label: 'Path' }, { value: 1, label: 'IP / CIDR' }]" />
      <template v-if="form.type === 0">
        <TextField v-model="form.path" :label="zorxauth ? 'Path prefix or pattern' : 'Path prefix'" required :placeholder="form.regex ? '^/api/.*$' : '/public/api/'">
          <template v-if="form.regex">A Go regular expression that matches the path</template>
          <template v-else>Starts with a slash and includes everything below it, such as /public/api/photo.png. Add the trailing slash.</template>
        </TextField>
        <SwitchField v-if="zorxauth" v-model="form.regex" label="Use a regular expression" />
        <SwitchField v-else v-model="form.caseSensitive" label="Case sensitive" description="Turn off if the upstream treats /public/ and /Public/ as the same" />
      </template>
      <template v-else>
        <TextField v-model="form.cidr" label="IP / CIDR" required placeholder="192.168.1.0/24" />
        <SwitchField v-model="form.trustProxy" label="Trust proxy headers" description="Read the client IP from X-Real-Ip, CF-Connecting-IP, X-Forwarded-For and similar headers" />
        <Notice v-if="form.trustProxy" kind="warning" title="Any client can forge these headers">
          Only use this when Connector sits behind a reverse proxy you trust, such as Cloudflare.
        </Notice>
      </template>
    </FormDialog>
  </div>
</template>
