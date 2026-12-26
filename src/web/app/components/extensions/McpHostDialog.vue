<script setup lang="ts">
import { reactive, watch } from 'vue'
import { toast } from 'vue-sonner'
import FormDialog from '@/components/common/FormDialog.vue'
import Notice from '@/components/common/Notice.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { run } from '@/lib/action'
import { useAccessStore } from '@/stores/access'
import { useAcmeStore } from '@/stores/acme'
import { useHostsStore } from '@/stores/hosts'
import { useIngressStore } from '@/stores/ingress'

/** Creates the proxy host that makes the MCP endpoint public. Only the domain has to be entered. */
const props = defineProps<{ port: number, publicURL: string }>()
const emit = defineEmits<{ created: [] }>()
const open = defineModel<boolean>('open', { required: true })
const form = reactive({ domain: '', access: 'default', certificate: true })

const access = useAccessStore()
const acme = useAcmeStore()
const hosts = useHostsStore()
const ingress = useIngressStore()
watch(open, (isOpen) => {
  if (!isOpen) return
  Object.assign(form, { domain: URL.parse(props.publicURL)?.hostname ?? '', access: 'default', certificate: true })
  access.load()
  ingress.load()
})

async function create() {
  const domain = form.domain.trim().toLowerCase()
  const created = await run(async () => {
    if (!/^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(domain)) throw new Error('Enter only a domain, such as mcp.example.com')
    // No login, as the endpoint checks the token itself. No uptime monitor, as it would report the endpoint when it is turned off.
    await hosts.add({ rootname: domain, ep: `127.0.0.1:${props.port}`, tls: false, access: form.access, tags: 'mcp', enableUtm: false })
  }, `Host ${domain} added`)
  if (!created) return false
  emit('created')
  if (ingress.tls && form.certificate) {
    toast.info('Requesting the certificate. This can take a few minutes.')
    // Not awaited, so the dialog can close
    run(() => acme.requestCertificate([domain]), 'Certificate installed')
  }
  return true
}
</script>

<template>
  <FormDialog v-model:open="open" title="Create a host for MCP" description="Claude connects from the internet, so the endpoint needs its own domain. Cancel if you only use it on this machine." :submit="create">
    <TextField v-model="form.domain" label="Domain" required autofocus autocomplete="off" spellcheck="false" placeholder="mcp.example.com" :description="`Its DNS record has to point to this server. Requests go to 127.0.0.1:${port}.`" />
    <SelectField v-model="form.access" label="Access rule" :options="access.options" description="A rule that only allows your AI provider is safer" />
    <SwitchField v-if="ingress.tls" v-model="form.certificate" label="Request a certificate" description="From your preferred authority. Turn off if you already have one for this domain." />
    <Notice v-if="ingress.tls === false || (ingress.port && ingress.port !== 443)" kind="warning">
      Claude only connects over HTTPS on port 443. Set this up in <RouterLink class="underline" to="/ingress">Ingress</RouterLink>, too.
    </Notice>
  </FormDialog>
</template>
