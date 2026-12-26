<script setup lang="ts">
import { GlobeIcon, LandmarkIcon, PlusIcon, RefreshCwIcon } from '@lucide/vue'
import { computed, reactive, ref, watch } from 'vue'
import { toast } from 'vue-sonner'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import SetupCheck from '@/components/certificates/SetupCheck.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { TableCell } from '@/components/ui/table'
import { useResource } from '@/composables/useResource'
import type { PreferredCA } from '@/lib/acme'
import { acmeTimeout, eabDirectories } from '@/lib/acme'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { splitList } from '@/lib/proxy'

const cas = [
  { value: 'Let\'s Encrypt', label: 'Let\'s Encrypt' },
  { value: 'ZeroSSL', label: 'ZeroSSL' },
  { value: 'custom', label: 'Custom ACME server' },
]

const settings = reactive({ enabled: false, email: '', ca: cas[0]!.value, url: '', skipTLS: false, kid: '', hmac: '' })
/** Requests and renewals need an email address, so they look at the stored one */
const savedEmail = ref('')
const { data: loaded, error: settingsError } = useResource(async () => {
  const [enabled, email, ca] = await Promise.all([
    api.get<boolean>('/api/acme/autoRenew/enable'),
    api.get<string>('/api/acme/autoRenew/email'),
    api.get<PreferredCA>('/api/acme/autoRenew/ca'),
  ])
  Object.assign(settings, { enabled, email, ca: ca.name || cas[0]!.value, url: ca.url, skipTLS: ca.skipTLS })
  savedEmail.value = email
  return true
})
async function setAutoRenew(enable?: boolean) {
  if (!await run(() => api.post('/api/acme/autoRenew/enable', { enable: !!enable }), enable ? 'Automatic renewal enabled' : 'Automatic renewal disabled')) settings.enabled = !enable
}
/** Store the EAB credentials that ZeroSSL and some other CAs need. Empty ones keep what is stored. */
async function saveEAB(ca: string, url: string, kid: string, hmac: string) {
  if (!kid.trim() && !hmac.trim()) return
  if (!kid.trim() || !hmac.trim()) throw new Error('Enter both the EAB key ID and the EAB HMAC key')
  const acmeDirectoryURL = ca === 'custom' ? url.trim() : eabDirectories[ca]
  if (acmeDirectoryURL) await api.get('/api/acme/autoRenew/setEAB', { kid: kid.trim(), hmacEncoded: hmac.trim(), acmeDirectoryURL })
}
async function saveEmail(email: string) {
  await api.post('/api/acme/autoRenew/email', { set: email.trim() })
  savedEmail.value = email.trim()
}
async function saveSettings() {
  await run(async () => {
    if (settings.ca === 'custom' && !settings.url.trim()) throw new Error('Enter the URL of the ACME server')
    await saveEmail(settings.email)
    await api.post('/api/acme/autoRenew/ca', { set: settings.ca, customURL: settings.ca === 'custom' ? settings.url.trim() : '', skipTLS: settings.ca === 'custom' && settings.skipTLS })
    if (settings.ca !== cas[0]!.value) await saveEAB(settings.ca, settings.url, settings.kid, settings.hmac)
    Object.assign(settings, { kid: '', hmac: '' })
  }, 'ACME settings updated')
}

// Which certificates are renewed
const renewAll = ref(true)
const selected = ref<string[]>([])
const { data: files, error: filesError, reload } = useResource(async () => {
  const [domains, expired, renewed] = await Promise.all([
    api.get<Record<string, string[]>>('/api/cert/listdomains', { compact: true }),
    api.get<{ domain: string[] | null }>('/api/acme/listExpiredDomains'),
    api.get<string[] | null>('/api/acme/autoRenew/listDomains'),
  ])
  renewAll.value = renewed?.[0] === '*'
  selected.value = renewAll.value ? [] : renewed ?? []
  return Object.entries(domains).map(([file, names]) => ({
    file,
    names,
    expired: names.some(name => expired.domain?.includes(name)),
  })).sort((a, b) => a.file.localeCompare(b.file))
})
function savePolicy() {
  return run(() => api.post('/api/acme/autoRenew/setDomains', renewAll.value ? { opr: 'setAuto' } : { opr: 'setSelected', domains: JSON.stringify(selected.value) }), 'Renewal policy updated')
}
async function renewNow() {
  await run(async () => toast.success(await api.get<string>('/api/acme/autoRenew/renewNow', {}, acmeTimeout)))
  reload()
}

const requestOpen = ref(false)
const checkOpen = ref(false)
const request = reactive({
  email: '',
  domains: '',
  filename: '',
  ca: cas[0]!.value,
  caURL: '',
  skipTLS: false,
  kid: '',
  hmac: '',
  dns: false,
  dnsServers: '',
  skipRecursive: false,
  skipAuthoritative: false,
})
const provider = ref('cloudflare')
const { data: providers } = useResource(async () => {
  const [names, labels] = await Promise.all([
    api.get<string[]>('/api/acme/dns/providers'),
    import('@/data/dns-providers.json').then(file => file.default as Record<string, string>),
  ])
  return names.map(value => ({ value, label: labels[value] ?? value })).sort((a, b) => a.label.localeCompare(b.label))
})
const credentials = ref<Record<string, string | boolean | number>>({})
const fields = useResource(async () => {
  const types = await api.get<Record<string, string>>('/api/acme/dns/providers', { name: provider.value })
  credentials.value = Object.fromEntries(Object.entries(types).map(([key, type]) => [key, initialValue(key, type)]))
  return Object.entries(types).map(([key, type]) => ({ key, type, advanced: type === 'int' || type === 'time.Duration' }))
})
watch(provider, fields.reload)
function initialValue(key: string, type: string) {
  if (type === 'bool') return false
  if (type === 'int') return key === 'HTTPTimeout' ? 300 : 10
  if (type === 'time.Duration') return { PollingInterval: 2, PropagationTimeout: 600 }[key] ?? 120
  return ''
}

// The name that covers all domains, such as example.com for a.example.com and b.example.com
const detectedName = computed(() => {
  const domains = splitList(request.domains)
  if (domains.length < 2) return domains[0] ?? ''
  const parts = domains.map(domain => domain.split('.').reverse())
  const common = parts[0]!.slice(0, parts[0]!.findIndex((part, i) => parts.some(p => p[i] !== part)) >>> 0)
  return common.length > 1 ? common.reverse().join('.') : ''
})

const severalDomains = computed(() => splitList(request.domains).length > 1)

function openRequest() {
  Object.assign(request, { email: '', domains: '', filename: '', ca: settings.ca, caURL: settings.url, skipTLS: settings.skipTLS, kid: '', hmac: '' })
  requestOpen.value = true
}
async function obtain() {
  const done = await run(async () => {
    const domains = splitList(request.domains)
    const filename = ((severalDomains.value && request.filename.trim()) || detectedName.value).replaceAll('*', '_')
    if (!domains.length) throw new Error('Enter at least one domain')
    if (!filename) throw new Error('Enter the matching rule, as these domains have nothing in common')
    if (!request.dns && domains.some(domain => domain.includes('*'))) throw new Error('Wildcard domains need a DNS challenge')
    const custom = request.ca === 'custom'
    if (custom && !request.caURL.trim()) throw new Error('Enter the URL of the ACME server')

    if (!savedEmail.value) {
      await saveEmail(request.email)
      settings.email = savedEmail.value
    }
    if (request.ca !== cas[0]!.value) await saveEAB(request.ca, request.caURL, request.kid, request.hmac)
    // Connector keeps the credentials it has when none are entered
    const texts = fields.data.value?.filter(field => field.type === 'string') ?? []
    if (request.dns && texts.some(field => String(credentials.value[field.key]).trim())) {
      const values = Object.fromEntries((fields.data.value ?? []).map(({ key, type }) => {
        const value = credentials.value[key]!
        return [key, type === 'bool' ? value : type === 'int' ? Number(value) : String(value).trim()]
      }))
      await api.post('/api/acme/autoRenew/setDNS', { filename, dnsProvider: provider.value, dnsCredentials: JSON.stringify(values), dnsServers: request.dnsServers.trim() })
    }
    await api.post('/api/acme/obtainCert', {
      domains: domains.join(','),
      filename,
      email: savedEmail.value,
      ca: request.ca,
      caURL: custom ? request.caURL.trim() : '',
      skipTLS: custom && request.skipTLS,
      dns: request.dns,
      dnsServers: request.dnsServers.trim(),
      disable_recursive_nss_check: request.skipRecursive,
      disable_authoritative_nss_check: request.skipAuthoritative,
    }, acmeTimeout)
  }, 'Certificate installed')
  if (done) reload()
  return done
}
</script>

<template>
  <PageHeader title="ACME" description="Get certificates from a public certificate authority and renew them automatically.">
    <Button variant="outline" @click="checkOpen = true">Check your setup</Button>
    <Button :disabled="!loaded" @click="openRequest"><PlusIcon data-icon="inline-start" /> Get certificate</Button>
  </PageHeader>
  <Notice v-if="settingsError" kind="error">{{ settingsError }}</Notice>

  <FlowStrip
    label="How a certificate is issued"
    :nodes="[
      { icon: GlobeIcon, title: 'Your domain', note: 'leads to this server' },
      { icon: RefreshCwIcon, title: 'Connector', note: 'asks and proves control', active: true },
      { icon: LandmarkIcon, title: cas.find(ca => ca.value === settings.ca)?.label ?? settings.ca, note: 'signs the certificate' },
    ]"
  />

  <Columns aside>
    <SectionCard title="Automatic renewal" description="Checked every day. Certificates are renewed before they expire.">
      <SwitchField v-model="settings.enabled" label="Renew certificates automatically" :description="savedEmail || !loaded ? undefined : 'Save your email first'" :disabled="!settings.enabled && !savedEmail" @update:model-value="setAutoRenew" />
      <SwitchField v-model="renewAll" label="All certificates" :description="renewAll ? 'Turn off to choose which ones to renew' : 'Select the certificates to renew below'" />
      <Notice v-if="renewAll && filesError" kind="error">{{ filesError }}</Notice>
      <DataTable v-if="!renewAll" :columns="['Renew', 'Certificate', 'Domains', 'Status']" :rows="files" :error="filesError" :row-key="row => row.file" empty="No certificate yet">
        <template #default="{ row }">
          <TableCell>
            <Checkbox :model-value="selected.includes(row.file)" :aria-label="`Renew ${row.file}`" @update:model-value="on => selected = on ? [...selected, row.file] : selected.filter(f => f !== row.file)" />
          </TableCell>
          <TableCell class="font-semibold">{{ row.file }}</TableCell>
          <TableCell class="font-mono text-[0.8125rem] whitespace-normal">{{ row.names.join(', ') }}</TableCell>
          <TableCell><Badge :variant="row.expired ? 'destructive' : 'success'">{{ row.expired ? 'Expired' : 'Valid' }}</Badge></TableCell>
        </template>
      </DataTable>
      <template #footer>
        <ActionButton :disabled="!files" :action="savePolicy">Save</ActionButton>
        <ActionButton variant="outline" :action="renewNow">Check and renew now</ActionButton>
      </template>
    </SectionCard>

    <SectionCard title="Certificate authority" description="Used for new certificates and for renewals.">
      <TextField v-model="settings.email" type="email" label="Email" placeholder="webmaster@example.com" description="The CA can send notices about expiring certificates to it" />
      <SelectField v-model="settings.ca" label="Preferred authority" :options="cas" />
      <template v-if="settings.ca === 'custom'">
        <TextField v-model="settings.url" label="ACME server URL" placeholder="https://example.com/acme/directory" />
        <SwitchField v-model="settings.skipTLS" label="Ignore certificate errors of the server" description="Not recommended" />
      </template>
      <div v-if="settings.ca !== cas[0]!.value" class="grid gap-5 @sm:grid-cols-2">
        <TextField v-model="settings.kid" label="EAB key ID" autocomplete="off" description="Leave empty to keep the stored one" />
        <TextField v-model="settings.hmac" label="EAB HMAC key" type="password" autocomplete="new-password" description="Leave empty to keep the stored one" />
      </div>
      <template #footer>
        <ActionButton :disabled="!loaded" :action="saveSettings">Save</ActionButton>
      </template>
    </SectionCard>
  </Columns>

  <FormDialog v-model:open="requestOpen" wide title="Get certificate" description="The authority checks that the domains lead to this server, over port 80 and 443 or with a DNS record. This can take a few minutes." action="Get certificate" :submit="obtain">
    <TextField v-model="request.domains" label="Domains" required placeholder="app.example.com, www.example.com" description="Separate several domains with commas" />
    <TextField v-if="severalDomains" v-model="request.filename" label="Matching rule" :placeholder="detectedName || 'example.com'" description="Name of the certificate, usually the part that all domains share. Found automatically if empty." />
    <TextField v-if="!savedEmail" v-model="request.email" type="email" required label="Email" placeholder="webmaster@example.com" description="The authority needs it. It is stored for later requests." />
    <SelectField v-model="request.ca" label="Certificate authority" :options="cas" />
    <template v-if="request.ca === 'custom'">
      <TextField v-model="request.caURL" label="ACME server URL" placeholder="https://example.com/acme/directory" />
      <SwitchField v-model="request.skipTLS" label="Ignore certificate errors of the server" description="Not recommended" />
    </template>
    <div v-if="request.ca !== cas[0]!.value" class="grid gap-5 @sm:grid-cols-2">
      <TextField v-model="request.kid" label="EAB key ID" autocomplete="off" description="Leave empty to keep the stored one" />
      <TextField v-model="request.hmac" label="EAB HMAC key" type="password" autocomplete="new-password" description="Leave empty to keep the stored one" />
    </div>
    <SwitchField v-model="request.dns" label="DNS challenge" description="Needed for wildcard domains and servers that are not reachable from the internet" />
    <template v-if="request.dns">
      <SelectField v-model="provider" label="DNS provider" :options="providers ?? []" description="Credentials are stored for each matching rule. Leave them empty to keep the stored ones." />
      <Notice v-if="fields.error.value" kind="error">{{ fields.error.value }}</Notice>
      <template v-for="field in fields.data.value?.filter(f => !f.advanced)" :key="field.key">
        <SwitchField v-if="field.type === 'bool'" :model-value="credentials[field.key] === true" :label="field.key" @update:model-value="on => credentials[field.key] = !!on" />
        <TextField v-else :model-value="String(credentials[field.key] ?? '')" :label="field.key" autocomplete="off" spellcheck="false" @update:model-value="value => credentials[field.key] = value ?? ''" />
      </template>
      <details>
        <summary class="cursor-pointer text-sm font-medium">Advanced DNS options</summary>
        <div class="mt-4 flex flex-col gap-5">
          <div class="grid gap-5 @sm:grid-cols-2">
            <TextField v-for="field in fields.data.value?.filter(f => f.advanced)" :key="field.key" type="number" min="1" :model-value="String(credentials[field.key] ?? '')" :label="field.type === 'time.Duration' ? `${field.key} (seconds)` : field.key" @update:model-value="value => credentials[field.key] = value ?? ''" />
          </div>
          <TextField v-model="request.dnsServers" label="Name servers (optional)" placeholder="ns.example.com" />
          <SwitchField v-model="request.skipRecursive" label="Skip the check of recursive name servers" description="Connector waits until the record is visible on the name servers above, or on public ones. Some CAs need this." />
          <SwitchField v-model="request.skipAuthoritative" label="Skip the check of authoritative name servers" description="For networks that block direct DNS queries to the internet" />
        </div>
      </details>
    </template>
  </FormDialog>
  <SetupCheck v-model:open="checkOpen" />
</template>
