<script setup lang="ts">
import { GlobeIcon, PencilIcon, PlusIcon, ServerIcon, ShieldBanIcon, ShieldCheckIcon, Trash2Icon } from '@lucide/vue'
import { computed, reactive, ref } from 'vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import AccessList from '@/components/security/AccessList.vue'
import QuickBan from '@/components/security/QuickBan.vue'
import { Button } from '@/components/ui/button'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { AccessRule } from '@/lib/proxy'

const { data: rules, error, reload } = useResource(() => api.get<(AccessRule & { TrustProxyHeadersOnly: boolean })[]>('/api/access/list'))
const selected = ref('default')
const rule = computed(() => rules.value?.find(r => r.ID === selected.value))

const open = ref(false)
const editing = ref(false)
const form = reactive({ name: '', desc: '', trustProxy: false })
function edit(existing: boolean) {
  editing.value = existing
  Object.assign(form, existing && rule.value
    ? { name: rule.value.Name, desc: rule.value.Desc, trustProxy: rule.value.TrustProxyHeadersOnly }
    : { name: '', desc: '', trustProxy: false })
  open.value = true
}
async function submit() {
  const name = form.name.trim()
  const done = editing.value
    ? await run(async () => {
        await api.post('/api/access/update', { id: selected.value, name, desc: form.desc.trim() })
        await api.post('/api/whitelist/trustProxy', { id: selected.value, enable: form.trustProxy })
      }, 'Access rule updated')
    : await run(() => api.post('/api/access/create', { name, desc: form.desc.trim(), trustProxy: form.trustProxy }), 'Access rule created')
  const known = new Set(rules.value?.map(r => r.ID))
  await reload()
  if (done && !editing.value) selected.value = rules.value?.find(r => !known.has(r.ID))?.ID ?? selected.value
  return done
}
async function remove() {
  if (!await confirm({ title: `Delete ${rule.value?.Name}?`, description: 'Hosts with this rule use the default rule from then on.', action: 'Delete rule' })) return
  if (!await run(() => api.post('/api/access/remove', { id: selected.value }), 'Access rule deleted')) return
  selected.value = 'default'
  reload()
}
</script>

<template>
  <PageHeader title="Access Control" description="Block or allow visitors by country and IP address.">
    <Button @click="edit(false)"><PlusIcon data-icon="inline-start" /> New access rule</Button>
  </PageHeader>
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <SectionCard title="Access rule" description="Select a rule for each host in its Security tab. Hosts without one use the default rule.">
    <div class="flex flex-wrap items-start gap-3">
      <div class="min-w-0 flex-1 basis-60">
        <SelectField v-model="selected" label="Rule" :options="(rules ?? []).map(r => ({ value: r.ID, label: r.Name }))" :description="rule?.Desc" />
      </div>
      <div class="flex gap-2 sm:mt-7">
        <Button variant="outline" :disabled="!rule" @click="edit(true)"><PencilIcon data-icon="inline-start" /> Edit</Button>
        <Button variant="outline" class="text-destructive hover:text-destructive" :disabled="!rule || selected === 'default'" @click="remove"><Trash2Icon data-icon="inline-start" /> Delete</Button>
      </div>
    </div>
  </SectionCard>

  <FlowStrip
    v-if="rule"
    :label="`What ${rule.Name} does with a visitor`"
    :nodes="[
      { icon: GlobeIcon, title: 'Visitors', note: 'all countries' },
      { icon: ShieldBanIcon, title: 'Blacklist', note: rule.BlacklistEnabled ? 'blocks its entries' : 'off, blocks nobody', active: rule.BlacklistEnabled },
      { icon: ShieldCheckIcon, title: 'Whitelist', note: rule.WhitelistEnabled ? 'only lets in its entries' : 'off, lets everyone in', active: rule.WhitelistEnabled },
      { icon: ServerIcon, title: 'Hosts', note: 'with this rule' },
    ]"
  />

  <Tabs default-value="blacklist">
    <TabsList>
      <TabsTrigger value="blacklist">Blacklist</TabsTrigger>
      <TabsTrigger value="whitelist">Whitelist</TabsTrigger>
      <TabsTrigger value="quickban">Quick ban</TabsTrigger>
    </TabsList>
    <TabsContent value="blacklist" class="flex flex-col gap-5"><AccessList kind="blacklist" :rule="selected" @changed="reload" /></TabsContent>
    <TabsContent value="whitelist" class="flex flex-col gap-5"><AccessList kind="whitelist" :rule="selected" @changed="reload" /></TabsContent>
    <TabsContent value="quickban" class="flex flex-col gap-5"><QuickBan :rule="selected" :enabled="!!rule?.BlacklistEnabled" /></TabsContent>
  </Tabs>

  <FormDialog v-model:open="open" :title="editing ? 'Edit access rule' : 'New access rule'" :action="editing ? 'Save' : 'Create'" :submit="submit">
    <TextField v-model="form.name" label="Name" required />
    <TextField v-model="form.desc" multiline label="Description" />
    <SwitchField v-model="form.trustProxy" label="Only trust proxy headers from trusted proxies">
      Ignore X-Real-IP and X-Forwarded-For unless the request comes from an address of the <RouterLink to="/trusted-proxies">Trusted Proxy</RouterLink> list.
    </SwitchField>
  </FormDialog>
</template>
