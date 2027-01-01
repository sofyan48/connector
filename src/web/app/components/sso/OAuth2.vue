<script setup lang="ts">
import { reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import TextField from '@/components/common/TextField.vue'
import { Button } from '@/components/ui/button'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

const path = '/api/sso/OAuth2'
const form = reactive({
  oauth2ClientId: '',
  oauth2ClientSecret: '',
  oauth2CodeChallengeMethod: 'PKCE_S256',
  oauth2WellKnownUrl: '',
  oauth2ServerUrl: '',
  oauth2TokenUrl: '',
  oauth2UserInfoUrl: '',
  oauth2Scopes: '',
  oauth2ConfigurationCacheTime: '',
})
const { data, error, reload } = useResource(async () => {
  const saved = await api.get<Partial<typeof form>>(path)
  for (const key of Object.keys(form) as (keyof typeof form)[]) form[key] = String(saved[key] ?? '')
  form.oauth2CodeChallengeMethod ||= 'plain'
  return true
})
function save() {
  return run(async () => {
    if (!form.oauth2ClientId || !form.oauth2ClientSecret) throw new Error('Enter the client ID and the client secret')
    if (!form.oauth2WellKnownUrl && !(form.oauth2ServerUrl && form.oauth2TokenUrl && form.oauth2UserInfoUrl && form.oauth2Scopes)) throw new Error('Enter the discovery URL, or the authorization, token and user info URLs with the scopes')
    await api.post(path, { ...form, oauth2ConfigurationCacheTime: form.oauth2ConfigurationCacheTime.trim() || '60s' })
  }, 'OAuth2 settings updated')
}
async function clear() {
  if (!await confirm({ title: 'Clear the OAuth2 settings?', description: 'Visitors cannot log in to hosts that use OAuth2 until it is set up again.', action: 'Clear settings' })) return
  if (await run(() => api.delete(path), 'OAuth2 settings cleared')) reload()
}
</script>

<template>
  <SectionCard title="OAuth 2.0" description="Log in with an OAuth2 or OpenID Connect provider.">
    <Notice v-if="error" kind="error">{{ error }}</Notice>
    <div class="grid items-start gap-5 @2xl:grid-cols-2">
      <TextField v-model="form.oauth2ClientId" label="Client ID" autocomplete="off" />
      <TextField v-model="form.oauth2ClientSecret" label="Client secret" type="password" autocomplete="new-password" />
      <SelectField v-model="form.oauth2CodeChallengeMethod" label="Code challenge" :options="[{ value: 'PKCE_S256', label: 'PKCE with SHA-256 (recommended)' }, { value: 'PKCE', label: 'PKCE' }, { value: 'plain', label: 'None' }]" />
      <TextField v-model="form.oauth2WellKnownUrl" label="Discovery URL" placeholder="https://id.example.com/.well-known/openid-configuration" description="The OpenID Connect discovery document. The settings below are optional with it." />
      <TextField v-model="form.oauth2ServerUrl" label="Authorization URL" description="Login page of the provider" />
      <TextField v-model="form.oauth2TokenUrl" label="Token URL" description="Exchanges the authentication code for an access token" />
      <TextField v-model="form.oauth2UserInfoUrl" label="User info URL" description="Validates the token" />
      <TextField v-model="form.oauth2Scopes" label="Scopes" placeholder="openid,email,profile" description="Needed to read information about the user. See the documentation of your provider." />
      <TextField v-model="form.oauth2ConfigurationCacheTime" label="Configuration cache time" placeholder="60s" description="Such as 1m, 10m or 1h. 60s by default." />
    </div>
    <template #footer>
      <ActionButton :disabled="!data" :action="save">Save</ActionButton>
      <Button variant="destructive-soft" @click="clear">Clear</Button>
    </template>
  </SectionCard>
</template>
