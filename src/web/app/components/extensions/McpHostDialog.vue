<script setup lang="ts">
import { reactive, watch } from 'vue'
import { toast } from 'vue-sonner'
import FormDialog from '@/components/common/FormDialog.vue'
import Notice from '@/components/common/Notice.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { useResource } from '@/composables/useResource'
import { requestCertificate } from '@/lib/acme'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { AccessRule } from '@/lib/proxy'

/** Creates the proxy host that makes the MCP endpoint public. Only the domain has to be entered. */
const props = defineProps<{ port: number, publicURL: string }>()
const emit = defineEmits<{ created: [] }>()
const open = defineModel<boolean>('open', { required: true })
const form = reactive({ domain: '', access: 'default', certificate: true })

const { data: accessRules } = useResource(() => api.get<AccessRule[]>('/api/access/list'))
const { data: ingress, reload } = useResource(async () => {
  const [tls, status] = await Promise.all([
    api.get<boolean>('/api/cert/tls'),
    api.get<{ Option: { Port: number } }>('/api/proxy/status'),
  ])
  return { tls, port: status.Option.Port }
})
watch(open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, { domain: URL.parse(props.publicURL)?.hostname ?? '', access: 'default', certificate: true })
  reload()
})

async function create() {
  const domain = form.domain.trim().toLowerCase()
  const created = await run(async () => {
    if (!/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(domain)) throw new Error('Enter only a domain, such as mcp.example.com')
    // No login, as the endpoint checks the token itself. No uptime monitor, as it would report the endpoint when it is turned off.
    await api.post('/api/proxy/add', { type: 'host', rootname: domain, ep: `127.0.0.1:${props.port}`, tls: false, access: form.access, tags: 'mcp', enableUtm: false })
  }, `Host ${domain} added`)
  if (!created) return false
  emit('created')
  if (ingress.value?.tls && form.certificate) {
    toast.info('Requesting the certificate. This can take a few minutes.')
    // Not awaited, so the dialog can close
    run(() => requestCertificate([domain]), 'Certificate installed')
  }
  return true
}
</script>

<template>
  <FormDialog v-model:open="open" title="Create a host for MCP" description="Claude connects from the internet, so the endpoint needs its own domain. Cancel if you only use it on this machine." action="Create host" :submit="create">
    <TextField v-model="form.domain" label="Domain" required autofocus autocomplete="off" spellcheck="false" placeholder="mcp.example.com" :description="`Its DNS record has to point to this server. Requests go to 127.0.0.1:${port}.`" />
    <SelectField v-model="form.access" label="Access rule" :options="(accessRules ?? [{ ID: 'default', Name: 'Default' }]).map(rule => ({ value: rule.ID, label: rule.Name }))" description="A rule that only allows your AI provider is safer" />
    <SwitchField v-if="ingress?.tls" v-model="form.certificate" label="Request a certificate" description="From your preferred authority. Turn off if you already have one for this domain." />
    <Notice v-if="ingress && (!ingress.tls || ingress.port !== 443)" kind="warning">
      Claude only connects over HTTPS on port 443. Set this up in <RouterLink class="underline" to="/ingress">Ingress</RouterLink>, too.
    </Notice>
  </FormDialog>
</template>
