<script setup lang="ts">
import { reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import CodePanel from '@/components/common/CodePanel.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import type { AccessToken } from '@/components/extensions/AccessTokens.vue'
import AccessTokens from '@/components/extensions/AccessTokens.vue'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

interface State {
  Settings: { Enabled: boolean, Redirects: boolean }
  /** Why certificates cannot be obtained */
  Problem: string
  Tokens: AccessToken[] | null
}
const form = reactive({ enabled: false, redirects: false })
const { data, error, reload } = useResource(async () => {
  const state = await api.get<State>('/api/domainapi/get')
  Object.assign(form, { enabled: state.Settings.Enabled, redirects: state.Settings.Redirects })
  return state
})
async function save() {
  if (await run(() => api.post('/api/domainapi/set', form), 'Domain API settings updated')) await reload()
}
const lifetimes = [{ value: '90', label: '90 days' }, { value: '365', label: '1 year' }, { value: '0', label: 'No expiry' }]
const url = `${location.origin}/api/v1/domains/customer.com`
const redirectUrl = `${location.origin}/api/v1/redirects/old-customer.com`
const example = `# Add a domain, or check it again
curl -X PUT -H "Authorization: Bearer <token>" -d '{"upstream": "http://10.0.0.5:3000"}' ${url}

# Status: waiting_dns, issuing, active or failed
curl -H "Authorization: Bearer <token>" ${url}

# Remove it
curl -X DELETE -H "Authorization: Bearer <token>" ${url}

# Redirect a domain, if redirects are allowed. Add it as a domain too to get a certificate
curl -X PUT -H "Authorization: Bearer <token>" -d '{"target": "https://www.example.com"}' ${redirectUrl}`
</script>

<template>
  <PageHeader title="Domain API" description="Lets your own application add and remove the domains of its customers. Each one gets a host, and a certificate once its DNS records point to this server." />
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Notice v-if="data?.Problem" kind="warning" title="Certificates cannot be obtained at the moment">{{ data.Problem }}</Notice>
  <SectionCard title="Settings">
    <SwitchField v-model="form.enabled" label="Enable the API" description="Domains that were already added keep working while it is off" />
    <SwitchField v-model="form.redirects" label="Allow redirects" description="Every token can then send visitors of unused domains and of its own domains to any address. Existing redirects keep working while it is off" />
    <template #footer><ActionButton :disabled="!data" :action="save">Save</ActionButton></template>
  </SectionCard>

  <AccessTokens path="/api/domainapi" :tokens="data && (data.Tokens ?? [])" placeholder="My application" :lifetimes="lifetimes" default-lifetime="365" @change="reload" />

  <CodePanel title="Usage" description="The API is part of this management interface. Reach it through a private network, or through a host with the upstream 127.0.0.1:8000. Do not open the management port itself to the internet." :code="example">
    <p class="text-muted-foreground">Your application must check that a customer owns a domain before adding it. For subdomains of your own domain, use one host such as *.app.example.com with a wildcard certificate instead, as the API refuses domains that another host already serves.</p>
  </CodePanel>
</template>
