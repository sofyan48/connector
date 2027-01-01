<script setup lang="ts">
import { PencilIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { computed, reactive, ref } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { run } from '@/lib/action'
import type { WAFRule } from '@/lib/proxy'
import { splitList } from '@/lib/proxy'

/** Edit WAF rules. `save` stores the whole list and throws when Connector refuses it. */
const props = defineProps<{ rules: WAFRule[], save: (rules: WAFRule[]) => Promise<unknown> }>()

const sorted = computed(() => [...props.rules].sort((a, b) => a.priority - b.priority))
const actions = [
  { value: 'deny(403)', label: 'Deny (403 Forbidden)' },
  { value: 'deny(404)', label: 'Deny (404 Not Found)' },
  { value: 'deny(502)', label: 'Deny (502 Bad Gateway)' },
  { value: 'allow', label: 'Allow' },
]

const invalid = '(invalid rule)'
function describe(rule: WAFRule) {
  return rule.match.expr?.expression ?? (rule.match.config?.srcIpRanges?.join(', ') || invalid)
}

const open = ref(false)
const editing = ref<WAFRule>()
const form = reactive({ priority: 1000 as number | string, description: '', mode: 'advanced', expression: '', ranges: '', action: 'deny(403)', preview: false })

function edit(rule?: WAFRule) {
  editing.value = rule
  const used = props.rules.map(r => r.priority).filter(p => p < 2147480000)
  Object.assign(form, {
    priority: rule?.priority ?? (used.length ? Math.floor(Math.max(...used) / 10) * 10 + 10 : 1000),
    description: rule?.description ?? '',
    mode: rule && !rule.match.expr ? 'basic' : 'advanced',
    expression: rule?.match.expr?.expression ?? '',
    ranges: rule?.match.config?.srcIpRanges?.join(', ') ?? '',
    action: rule?.action ?? 'deny(403)',
    preview: rule?.preview ?? false,
  })
  open.value = true
}

function submit() {
  const rule: WAFRule = {
    priority: Number(form.priority),
    description: form.description.trim(),
    match: form.mode === 'advanced'
      ? { expr: { expression: form.expression.trim() } }
      : { versionedExpr: 'SRC_IPS_V1', config: { srcIpRanges: splitList(form.ranges) } },
    action: form.action,
    preview: form.preview,
  }
  return run(() => props.save([...props.rules.filter(r => r !== editing.value), rule]), 'WAF rule saved')
}

function setPreview(rule: WAFRule, preview: boolean) {
  return run(() => props.save(props.rules.map(r => r === rule ? { ...r, preview } : r)), preview ? 'WAF rule set to preview' : 'WAF rule is now enforced')
}

async function remove(rule: WAFRule) {
  if (!await confirm({ title: `Remove WAF rule ${rule.priority}?`, description: rule.description || describe(rule), action: 'Remove rule' })) return
  // Connector refuses a list with an invalid rule, so remove all of those together
  const broken = describe(rule) === invalid
  await run(() => props.save(props.rules.filter(r => r !== rule && !(broken && describe(r) === invalid))), 'WAF rule removed')
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <DataTable :columns="['Priority', 'Match', 'Action', 'Preview', '']" :rows="sorted" :row-key="row => row.priority" empty="No WAF rule">
      <template #default="{ row }">
        <TableCell class="tabular-nums">{{ row.priority }}</TableCell>
        <TableCell class="max-w-md whitespace-normal">
          <div v-if="row.description">{{ row.description }}</div>
          <code class="text-muted-foreground text-xs break-all">{{ describe(row) }}</code>
        </TableCell>
        <TableCell>{{ row.action }}</TableCell>
        <TableCell>
          <Switch :model-value="row.preview" aria-label="Preview only" @update:model-value="on => setPreview(row, on)" />
        </TableCell>
        <TableCell>
          <div class="flex justify-end gap-1.5">
            <IconButton :icon="PencilIcon" variant="info" label="Edit" @click="edit(row)" />
            <IconButton :icon="Trash2Icon" label="Remove" variant="destructive-soft" @click="remove(row)" />
          </div>
        </TableCell>
      </template>
    </DataTable>
    <Button type="button" variant="outline" size="sm" class="self-start" @click="edit()">
      <PlusIcon data-icon="inline-start" /> Add WAF rule
    </Button>

    <FormDialog v-model:open="open" wide :title="editing ? `Edit rule ${editing.priority}` : 'Add WAF rule'" description="The matching rule with the lowest priority number decides. Requests that match no rule are allowed." :submit="submit">
      <TextField v-model="form.priority" type="number" min="0" max="2147483647" required label="Priority" description="0 is evaluated first. Leave gaps, such as 1000 and 1010, to insert rules later." />
      <TextField v-model="form.description" label="Description (optional)" maxlength="256" placeholder="Block admin panel" />
      <SelectField v-model="form.mode" label="Mode" :options="[{ value: 'advanced', label: 'Advanced (expression)' }, { value: 'basic', label: 'Basic (source IP ranges)' }]" />
      <TextField v-if="form.mode === 'advanced'" v-model="form.expression" multiline rows="3" maxlength="2048" spellcheck="false" required class="font-mono" label="Expression" placeholder="request.path.urlDecode().lower().startsWith('/admin')" />
      <TextField v-else v-model="form.ranges" required label="Source IP ranges" placeholder="198.51.100.0/24, 2001:db8::/32" description="Up to 10 addresses or CIDRs, separated by commas. * matches any address." />
      <SelectField v-model="form.action" label="Action" :options="actions" />
      <SwitchField v-model="form.preview" label="Preview only" description="Log matches without enforcing the action" />
      <details class="text-muted-foreground text-sm">
        <summary class="text-foreground cursor-pointer font-medium">Writing expressions</summary>
        <ul class="mt-2 flex list-disc flex-col gap-2 pl-5 [&_code]:text-xs [&_code]:break-all">
          <li>Rules follow the <a class="underline" href="https://docs.cloud.google.com/armor/docs/create-security-policy-rules" target="_blank" rel="noopener">Google Cloud Armor</a> rule definition.</li>
          <li>Attributes: <code>origin.ip</code>, <code>origin.user_ip</code>, <code>origin.region_code</code>, <code>request.method</code>, <code>request.path</code>, <code>request.query</code>, <code>request.scheme</code>, <code>request.headers['name']</code> (lowercase names).</li>
          <li>Functions: <code>contains</code>, <code>startsWith</code>, <code>endsWith</code>, <code>matches</code>, <code>lower</code>, <code>upper</code>, <code>urlDecode</code>, <code>urlDecodeUni</code>, <code>base64Decode</code>, <code>utf8ToUnicode</code>, <code>inIpRange</code>, <code>has</code>, <code>size</code>, <code>int</code>.</li>
          <li>Path and query are not decoded. Use <code>urlDecode()</code> before <code>lower()</code>: <code>%41</code> only becomes a letter once decoded. Write regular expressions as raw strings: <code>matches(r'union\s+select')</code>.</li>
          <li><code>origin.ip</code> and Basic mode use the address of the connection. Behind another proxy or CDN, use <code>origin.user_ip</code>, which follows the trusted proxy settings.</li>
          <li>Allow only skips the remaining rules in this list. Block common exploits and the other protections still apply.</li>
          <li>OWASP signatures for SQL injection and XSS: <code>evaluatePreconfiguredWaf('sqli-v422-stable', {'sensitivity': 1})</code> or <code>'xss-v422-stable'</code>. Sensitivity goes from 1 to 4 (default). Higher levels find more attacks but also block more legitimate requests. Start with 1 and Preview.</li>
          <li>If a signature blocks legitimate requests, copy its ID from the system log and exclude it: <code>{'sensitivity': 1, 'opt_out_rule_ids': ['owasp-crs-v042200-id942100-sqli']}</code>.</li>
          <li>The signatures check the first 8 KB of the path, query, each header and the body (forms, JSON and XML). Other expressions cannot read the body.</li>
          <li>Checking the body waits up to 15 seconds for its first 8 KB, then answers with 408, also in Preview. Exclude paths that stream JSON: <code>!request.path.startsWith('/stream') &amp;&amp; evaluatePreconfiguredWaf(...)</code>.</li>
        </ul>
      </details>
    </FormDialog>
  </div>
</template>
