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
import { run } from '@/lib/action'
import { useAccessStore } from '@/stores/access'

const access = useAccessStore()
access.load()
const selected = ref('default')
const rule = computed(() => access.find(selected.value))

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
  const values = { name: form.name.trim(), desc: form.desc.trim(), trustProxy: form.trustProxy }
  if (editing.value) return run(() => access.update(selected.value, values), 'Access rule updated')
  return run(async () => selected.value = await access.create(values) ?? selected.value, 'Access rule created')
}
async function remove() {
  if (!await confirm({ title: `Delete ${rule.value?.Name}?`, description: 'Hosts with this rule use the default rule from then on.', action: 'Delete rule' })) return
  if (!await run(() => access.remove(selected.value), 'Access rule deleted')) return
  selected.value = 'default'
}
</script>

<template>
  <PageHeader title="Access Control" description="Block or allow visitors by country and IP address.">
    <Button @click="edit(false)"><PlusIcon data-icon="inline-start" /> New access rule</Button>
  </PageHeader>
  <Notice v-if="access.error" kind="error">{{ access.error }}</Notice>
  <SectionCard title="Access rule" description="Select a rule for each host in its Security tab. Hosts without one use the default rule.">
    <div class="flex flex-wrap items-start gap-3">
      <div class="min-w-0 flex-1 basis-60">
        <SelectField v-model="selected" label="Rule" :options="access.options" :description="rule?.Desc" />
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
    <TabsContent value="blacklist" class="flex flex-col gap-5"><AccessList kind="blacklist" :rule="selected" @changed="access.load" /></TabsContent>
    <TabsContent value="whitelist" class="flex flex-col gap-5"><AccessList kind="whitelist" :rule="selected" @changed="access.load" /></TabsContent>
    <TabsContent value="quickban" class="flex flex-col gap-5"><QuickBan :rule="selected" :enabled="!!rule?.BlacklistEnabled" /></TabsContent>
  </Tabs>

  <FormDialog v-model:open="open" :title="editing ? 'Edit access rule' : 'New access rule'" :submit="submit">
    <TextField v-model="form.name" label="Name" required />
    <TextField v-model="form.desc" multiline label="Description" />
    <SwitchField v-model="form.trustProxy" label="Only trust proxy headers from trusted proxies">
      Ignore X-Real-IP and X-Forwarded-For unless the request comes from an address of the <RouterLink to="/trusted-proxies">Trusted Proxy</RouterLink> list.
    </SwitchField>
  </FormDialog>
</template>
