<script setup lang="ts">
import { ArrowLeftIcon, ExternalLinkIcon, Trash2Icon } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import ActionButton from '@/components/common/ActionButton.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import HostGeneral from '@/components/hosts/HostGeneral.vue'
import HostHeaders from '@/components/hosts/HostHeaders.vue'
import HostSecurity from '@/components/hosts/HostSecurity.vue'
import HostTls from '@/components/hosts/HostTls.vue'
import HostUpstreams from '@/components/hosts/HostUpstreams.vue'
import HostWebSocket from '@/components/hosts/HostWebSocket.vue'
import VdirEditor from '@/components/hosts/VdirEditor.vue'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { confirm } from '@/composables/useConfirm'
import { run } from '@/lib/action'
import type { HostForm } from '@/lib/proxy'
import { hostPath, saveHostForm, toHostForm } from '@/lib/proxy'
import { useHostsStore } from '@/stores/hosts'

const props = defineProps<{ name: string, tab?: string }>()
const router = useRouter()
const tabs = [
  { value: 'general', label: 'General' },
  { value: 'upstreams', label: 'Upstreams' },
  { value: 'paths', label: 'Virtual directories' },
  { value: 'security', label: 'Security' },
  { value: 'tls', label: 'TLS' },
  { value: 'headers', label: 'Headers' },
  { value: 'websocket', label: 'WebSocket' },
]

const hosts = useHostsStore()
// The tabs fill in their forms once, so they wait for the current state instead of what another page loaded before
const ready = ref(false)
const host = computed(() => ready.value ? hosts.find(props.name) : undefined)
hosts.load().then(() => ready.value = true)
watch(() => props.name, hosts.load)

const form = ref<HostForm>()
const saved = ref('')
const dirty = computed(() => !!form.value && JSON.stringify(form.value) !== saved.value)
function reset() {
  form.value = host.value && toHostForm(host.value)
  saved.value = JSON.stringify(form.value) ?? ''
}
watch(host, (value, old) => {
  // Keep changes that are not saved yet when something else of the host was changed
  if (!dirty.value || value?.RootOrMatchingDomain !== old?.RootOrMatchingDomain) reset()
})

async function save() {
  if (!host.value || !form.value) return
  if (!await run(() => saveHostForm(host.value!, form.value!), 'Host updated')) return
  saved.value = JSON.stringify(form.value)
  await hosts.load()
}
async function toggle() {
  const enable = host.value!.Disabled
  await run(() => hosts.setEnabled(props.name, enable), enable ? 'Host enabled' : 'Host disabled')
  await hosts.load()
}
async function remove() {
  if (!await confirm({ title: `Delete ${props.name}?`, description: 'The host and all its settings are removed. This cannot be undone.', action: 'Delete host' })) return
  if (await run(() => hosts.remove(props.name), 'Host deleted')) router.push('/hosts')
}
</script>

<template>
  <Button variant="ghost" size="sm" as-child class="-mb-3 -ml-2.5 self-start">
    <RouterLink to="/hosts"><ArrowLeftIcon data-icon="inline-start" /> Hosts</RouterLink>
  </Button>
  <PageHeader :title="name">
    <template #badge>
      <StatusBadge v-if="host" :variant="host.Disabled ? 'secondary' : 'success'">{{ host.Disabled ? 'Disabled' : 'Enabled' }}</StatusBadge>
    </template>
    <template v-if="host">
      <Button v-if="!name.includes('*')" variant="outline" as-child>
        <a :href="`//${name}`" target="_blank" rel="noopener"><ExternalLinkIcon data-icon="inline-start" /> Open</a>
      </Button>
      <ActionButton :variant="host.Disabled ? 'success' : 'warning'" :action="toggle">{{ host.Disabled ? 'Enable' : 'Disable' }}</ActionButton>
      <Button variant="destructive" @click="remove">
        <Trash2Icon data-icon="inline-start" /> Delete
      </Button>
    </template>
  </PageHeader>

  <Notice v-if="hosts.error" kind="error">{{ hosts.error }}</Notice>
  <Notice v-else-if="ready && !host">There is no host with this name.</Notice>
  <Skeleton v-else-if="!host || !form" class="h-64" />
  <Tabs v-else :key="name" :model-value="tab || 'general'" @update:model-value="value => router.replace(hostPath(name, String(value)))">
    <div class="-mx-4 overflow-x-auto px-4 md:mx-0 md:px-0">
      <TabsList>
        <TabsTrigger v-for="item in tabs" :key="item.value" :value="item.value">{{ item.label }}</TabsTrigger>
      </TabsList>
    </div>
    <TabsContent value="general" class="flex flex-col gap-5">
      <HostGeneral v-model:form="form" :host="host" @changed="hosts.load" @renamed="value => router.replace(hostPath(value))" />
    </TabsContent>
    <TabsContent value="upstreams" class="flex flex-col gap-5">
      <HostUpstreams v-model:form="form" :host="host" @changed="hosts.load" />
    </TabsContent>
    <TabsContent value="paths" class="flex flex-col gap-5">
      <VdirEditor :host="name" @changed="hosts.load" />
    </TabsContent>
    <TabsContent value="security" class="flex flex-col gap-5">
      <HostSecurity v-model:form="form" :host="host" @changed="hosts.load" />
    </TabsContent>
    <TabsContent value="tls" class="flex flex-col gap-5">
      <HostTls :host="host" @changed="hosts.load" />
    </TabsContent>
    <TabsContent value="headers" class="flex flex-col gap-5">
      <HostHeaders :domain="name" />
    </TabsContent>
    <TabsContent value="websocket" class="flex flex-col gap-5">
      <HostWebSocket v-model:form="form" />
    </TabsContent>
  </Tabs>

  <div v-if="dirty" class="ink sticky bottom-4 z-10 flex flex-wrap items-center gap-2 rounded-2xl py-3 pr-3 pl-5 shadow-lg">
    <p class="text-sm font-medium">You have unsaved changes</p>
    <div class="ml-auto flex gap-2">
      <Button variant="outline" @click="reset">Discard</Button>
      <ActionButton :action="save">Save changes</ActionButton>
    </div>
  </div>
</template>
