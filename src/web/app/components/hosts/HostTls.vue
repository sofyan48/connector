<script setup lang="ts">
import { computed, reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from '@/components/ui/field'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { TableCell } from '@/components/ui/table'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api, withQuery } from '@/lib/api'
import type { ProxyHost } from '@/lib/proxy'
import { useAcmeStore } from '@/stores/acme'
import { useClientCAsStore } from '@/stores/clientCAs'

const props = defineProps<{ host: ProxyHost }>()
const emit = defineEmits<{ changed: [] }>()
const name = props.host.RootOrMatchingDomain
const domains = computed(() => [name, ...(props.host.MatchingDomainAlias ?? [])])
const wildcard = computed(() => domains.value.some(domain => domain.includes('*')))

const { data: resolved, error, reload } = useResource(() => api.get<{ domain_key_pair: Record<string, string> }>('/api/cert/resolve', { domain: name }))
const { data: certificates, reload: reloadCertificates } = useResource(async () => await api.get<string[] | null>('/api/cert/list') ?? [])
const acme = useAcmeStore()
const clientCAs = useClientCAsStore()
clientCAs.load()

const options = props.host.TlsOptions
const tls = reactive({ sni: !options?.DisableSNI, legacy: !options?.DisableLegacyCertificateMatching, auto: !!options?.EnableAutoHTTPS })
async function saveTls() {
  await run(() => api.post('/api/proxy/setTlsConfig', {
    ep: name,
    tlsConfig: JSON.stringify({ DisableSNI: !tls.sni, DisableLegacyCertificateMatching: !tls.legacy, EnableAutoHTTPS: tls.auto }),
  }), 'TLS settings updated')
  reload()
  emit('changed')
}
async function setCertificate(domain: string, certname: unknown) {
  await run(() => api.post('/api/cert/setPreferredCertificate', { domain, certname: String(certname) }), 'Preferred certificate updated')
  reload()
}

const mtls = reactive({ mode: options?.MTLSMode || 'off', cas: [...options?.MTLSCAs ?? []], bypassAuth: !!options?.MTLSBypassAuth })
async function saveMtls() {
  await run(async () => {
    if (mtls.mode !== 'off' && !mtls.cas.length) throw new Error('Select at least one client CA')
    await api.post('/api/mtls/setHostConfig', { ep: name, mode: mtls.mode, cas: JSON.stringify(mtls.cas), bypassAuth: mtls.bypassAuth })
  }, 'Client certificate settings updated')
  emit('changed')
}

async function getCertificate(action: () => Promise<unknown>, message: string) {
  if (await run(action, message)) {
    reload()
    reloadCertificates()
  }
}
const selfSign = () => api.post(withQuery('/api/cert/selfsign', { cn: name }), { domains: JSON.stringify(domains.value) })
</script>

<template>
  <Columns>
    <SectionCard title="Certificates" description="The certificate that visitors get for each hostname.">
      <DataTable :columns="['Hostname', 'Certificate']" :rows="domains" :error="error" :row-key="row => row">
        <template #default="{ row }">
          <TableCell>{{ row }}</TableCell>
          <TableCell>
            <span v-if="tls.sni">{{ resolved?.domain_key_pair[row] || 'Fallback certificate' }}</span>
            <NativeSelect v-else :model-value="resolved?.domain_key_pair[row] ?? ''" :aria-label="`Certificate of ${row}`" @update:model-value="value => setCertificate(row, value)">
              <NativeSelectOption value="" disabled>Fallback certificate</NativeSelectOption>
              <NativeSelectOption v-for="certificate in certificates" :key="certificate" :value="certificate">{{ certificate }}</NativeSelectOption>
            </NativeSelect>
          </TableCell>
        </template>
      </DataTable>
      <SwitchField v-model="tls.sni" label="Select automatically (SNI)" description="Turn off to choose the certificate of each hostname yourself" @update:model-value="saveTls" />
      <SwitchField v-model="tls.legacy" label="Match by file name" description="Faster but less accurate than reading the names in the certificate" @update:model-value="saveTls" />
      <SwitchField v-model="tls.auto" label="Auto HTTPS" description="Work in progress. Requests a certificate for the domain automatically." @update:model-value="saveTls" />
      <template #footer>
        <ActionButton :disabled="wildcard" :action="() => getCertificate(() => acme.requestCertificate(domains), 'Certificate installed')">Get certificate</ActionButton>
        <ActionButton variant="outline" :action="() => getCertificate(selfSign, 'Self-signed certificate created')">Create self-signed certificate</ActionButton>
        <p v-if="wildcard" class="text-muted-foreground text-sm">Wildcard names need a DNS challenge. Request those on the <RouterLink class="underline" to="/acme">ACME page</RouterLink>.</p>
      </template>
    </SectionCard>

    <SectionCard title="Client certificate (mTLS)" description="Ask visitors for a client certificate issued by a CA you trust.">
      <SelectField
        v-model="mtls.mode"
        label="Mode"
        :options="[
          { value: 'off', label: 'Off' },
          { value: 'optional', label: 'Optional: verify the certificate if there is one' },
          { value: 'required', label: 'Required: reject visitors without a valid certificate' },
        ]"
      />
      <template v-if="mtls.mode !== 'off'">
        <FieldSet>
          <FieldLegend variant="label">Trusted client CAs</FieldLegend>
          <FieldDescription v-if="!clientCAs.cas?.length">
            There is no client CA yet. Add one on the <RouterLink to="/mtls">mTLS page</RouterLink>.
          </FieldDescription>
          <FieldGroup class="gap-3">
            <Field v-for="ca in clientCAs.cas" :key="ca.Name" orientation="horizontal">
              <Checkbox :id="`ca-${ca.Name}`" :model-value="mtls.cas.includes(ca.Name)" @update:model-value="on => mtls.cas = on ? [...mtls.cas, ca.Name] : mtls.cas.filter(c => c !== ca.Name)" />
              <FieldLabel :for="`ca-${ca.Name}`">{{ ca.Name }}{{ ca.Expired ? ' (expired)' : '' }}</FieldLabel>
            </Field>
          </FieldGroup>
        </FieldSet>
        <SwitchField v-model="mtls.bypassAuth" label="Skip login with a valid certificate" description="Visitors without one still have to log in, if this host requires it" />
      </template>
      <Notice v-if="mtls.mode === 'required'" kind="warning" title="Install a client certificate on your device first">
        Without it you cannot open this host anymore. Plain HTTP access to this host is refused as well.
      </Notice>
      <template #footer>
        <ActionButton variant="outline" :action="saveMtls">Save client certificate settings</ActionButton>
      </template>
    </SectionCard>
  </Columns>
</template>
