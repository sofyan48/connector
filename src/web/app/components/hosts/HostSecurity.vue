<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Columns from '@/components/common/Columns.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import Notice from '@/components/common/Notice.vue'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { AccessRule, Credential, HostForm, ProxyHost, WAFRule } from '@/lib/proxy'
import { authMethods, mitigationActions } from '@/lib/proxy'
import AuthExceptions from './AuthExceptions.vue'
import CredentialList from './CredentialList.vue'
import WafRules from './WafRules.vue'

const props = defineProps<{ host: ProxyHost }>()
const emit = defineEmits<{ changed: [] }>()
const form = defineModel<HostForm>('form', { required: true })
const name = props.host.RootOrMatchingDomain

const { data: accessRules } = useResource(() => api.get<AccessRule[]>('/api/access/list'))
const accessRule = ref(props.host.AccessFilterUUID || 'default')
const ruleInfo = computed(() => accessRules.value?.find(rule => rule.ID === accessRule.value))
watch(() => props.host.AccessFilterUUID, id => accessRule.value = id || 'default')
async function setAccessRule(id?: string) {
  if (!id || id === (props.host.AccessFilterUUID || 'default')) return
  await run(() => api.post('/api/access/attach', { id, host: name }), 'Access rule updated')
  emit('changed')
}

const { data: usernames, reload } = useResource(async () => await api.get<string[] | null>('/api/proxy/updateCredentials', { ep: name }) ?? [])
// An empty password keeps the stored one
const credentials = computed<Credential[]>({
  get: () => (usernames.value ?? []).map(username => ({ username, password: '' })),
  async set(value) {
    await run(() => api.post('/api/proxy/updateCredentials', { ep: name, creds: JSON.stringify(value) }), 'Credentials updated')
    reload()
  },
})

const waf = useResource(async () => await api.get<WAFRule[] | null>('/api/proxy/waf/list', { ep: name }) ?? [])
async function saveWaf(rules: WAFRule[]) {
  try {
    await api.post('/api/proxy/waf/set', { ep: name, rules: JSON.stringify(rules) })
  }
  finally {
    await waf.reload()
  }
}
</script>

<template>
  <Columns>
    <div class="flex flex-col gap-4">
      <SectionCard title="Login" description="Who can open this host.">
        <SelectField v-model="form.authprovider" label="Authentication" :options="authMethods">
          Forward Auth, OAuth2 and Connector Auth are set up on the <RouterLink to="/sso">SSO page</RouterLink>.
        </SelectField>
        <template v-if="form.authprovider === 1">
          <h3 class="font-medium">Credentials</h3>
          <CredentialList v-model="credentials" />
        </template>
        <template v-if="form.authprovider === 1 || form.authprovider === 4">
          <h3 class="font-medium">Exceptions</h3>
          <AuthExceptions :key="form.authprovider" :host="name" :method="form.authprovider === 1 ? 'basic' : 'zorxauth'" />
        </template>
      </SectionCard>

      <SectionCard title="Access rule" description="Filter visitors with the blacklist and whitelist of a rule.">
        <SelectField
          v-model="accessRule"
          label="Rule"
          :options="(accessRules ?? []).map(rule => ({ value: rule.ID, label: rule.Name }))"
          :description="ruleInfo && `Blacklist ${ruleInfo.BlacklistEnabled ? 'on' : 'off'}, whitelist ${ruleInfo.WhitelistEnabled ? 'on' : 'off'}. ${ruleInfo.Desc}`"
          @update:model-value="setAccessRule"
        />
      </SectionCard>
    </div>

    <div class="flex flex-col gap-4">
      <SectionCard title="Limits">
        <SwitchField v-model="form.rate" label="Rate limit" description="Requests over the limit get error 429" />
        <TextField v-if="form.rate" v-model="form.ratenum" type="number" min="1" label="Requests per second for each IP" />
        <TextField v-model="form.allowedMethods" label="Allowed HTTP methods (optional)" placeholder="All methods" autocapitalize="characters">
          Separated by commas, such as GET, HEAD, POST. Other methods get error 405. Methods of the
          <a href="https://www.iana.org/assignments/http-methods" target="_blank" rel="noopener">IANA registry</a> are supported, including those of WebDAV and CalDAV.
        </TextField>
      </SectionCard>

      <SectionCard title="CAPTCHA">
        <SwitchField v-model="form.captcha" label="Require a CAPTCHA" description="Visitors solve a challenge before they can open this host" />
        <template v-if="form.captcha">
          <SelectField v-model="form.captchaProvider" label="Provider" :options="[{ value: 0, label: 'Cloudflare Turnstile' }, { value: 1, label: 'Google reCAPTCHA' }]" />
          <div class="grid gap-5 @sm:grid-cols-2">
            <TextField v-model="form.captchaSiteKey" label="Site key" autocomplete="off" />
            <TextField v-model="form.captchaSecretKey" label="Secret key" type="password" autocomplete="new-password" />
          </div>
          <TextField v-model="form.captchaSessionDuration" type="number" min="60" max="86400" label="Session (seconds)" description="How long visitors have access after solving it" />
          <template v-if="form.captchaProvider === 1">
            <SelectField v-model="form.captchaRecaptchaVersion" label="reCAPTCHA version" :options="[{ value: 'v2', label: 'v2 (checkbox)' }, { value: 'v3', label: 'v3 (invisible)' }]" />
            <TextField v-if="form.captchaRecaptchaVersion === 'v3'" v-model="form.captchaRecaptchaScore" type="number" min="0" max="1" step="0.1" label="Minimum score" description="From 0 to 1. Higher is stricter, 0.5 is recommended." />
          </template>
          <TextField v-model="form.captchaPathPrefixes" multiline rows="3" label="Protected paths (optional)" :placeholder="'/form\n/api'" description="One path prefix per line. Leave empty to protect all paths." />
        </template>
      </SectionCard>
    </div>
  </Columns>

  <SectionCard title="Exploit prevention">
    <div class="grid items-start gap-5 @2xl:grid-cols-2">
      <SwitchField v-model="form.blockCommonExploits" label="Block common exploits" description="Detect SQL injection, XSS, path traversal and similar requests" />
      <SwitchField v-model="form.blockAICrawlers" label="Block AI and other crawlers" description="Experimental. Blocks known crawlers and automated agents." />
    </div>
    <SelectField v-if="form.blockCommonExploits || form.blockAICrawlers" v-model="form.mitigationAction" label="Response to blocked requests" :options="mitigationActions" />
    <h3 class="font-medium">WAF rules</h3>
    <Notice v-if="waf.error.value" kind="error">{{ waf.error.value }}</Notice>
    <WafRules v-else :rules="waf.data.value ?? []" :save="saveWaf" />
  </SectionCard>
</template>
