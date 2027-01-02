<script setup lang="ts">
import { computed, reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SelectField from '@/components/common/SelectField.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import FormCard from '@/components/settings/FormCard.vue'
import { Skeleton } from '@/components/ui/skeleton'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

interface Settings { Enabled: boolean, BaseURL: string, Model: string, Language: string, MaskClientIPs: boolean }

const form = reactive({ Enabled: false, BaseURL: '', Model: '', Language: '', MaskClientIPs: true, APIKey: '' })
const { data, error, reload } = useResource(async () => {
  const result = await api.get<{ Settings: Settings, HasKey: boolean, Languages: string[] }>('/api/securityevents/ai/get')
  const { Enabled, BaseURL, Model, Language, MaskClientIPs } = result.Settings
  Object.assign(form, { Enabled, BaseURL, Model, Language, MaskClientIPs, APIKey: '' })
  return result
})
// Like in mod/eventai, which does not send a saved key to another server
const keepsKey = computed(() => !!data.value?.HasKey && form.BaseURL.trim().replace(/\/+$/, '').replace(/\/chat\/completions$/, '') === data.value.Settings.BaseURL)
const server = computed(() => URL.parse(form.BaseURL.trim()))
const unencrypted = computed(() => server.value?.protocol === 'http:' && !['localhost', '127.0.0.1', '[::1]'].includes(server.value.hostname))
const languages = computed(() => (data.value?.Languages ?? []).map(value => ({ value, label: value })))

async function save() {
  // A new server, key or model is tried out first
  if (await run(() => api.post('/api/securityevents/ai/set', { settings: JSON.stringify(form) }, 75_000), form.Enabled ? 'AI analysis is on' : 'Saved, AI analysis is turned off')) await reload()
}
async function removeKey() {
  if (!await confirm({ title: 'Remove the API key?', description: 'This turns the AI analysis off. Results are kept.', action: 'Remove key' })) return
  if (await run(() => api.post('/api/securityevents/ai/removekey'), 'API key removed')) await reload()
}
</script>

<template>
  <PageHeader title="AI Analysis" description="Lets a language model judge a security event: what the client tried, if it may have worked, and what to do next.">
    <template #badge><StatusBadge v-if="data" :variant="data.Settings.Enabled ? 'success' : 'secondary'">{{ data.Settings.Enabled ? 'On' : 'Off' }}</StatusBadge></template>
  </PageHeader>
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Skeleton v-else-if="!data" class="h-96" />
  <FormCard v-else title="Settings" action="Save" :submit="save">
    <SwitchField v-model="form.Enabled" label="Enable AI analysis">
      Events are only sent when you select Analyze with AI in <RouterLink class="underline" to="/security-events">Security Events</RouterLink>
    </SwitchField>
    <Notice v-if="!form.Enabled && form.Model.trim()" kind="warning">AI analysis is off, so events cannot be analyzed. Turn on Enable AI analysis and save to use this server.</Notice>
    <div class="grid items-start gap-5 @2xl:grid-cols-2">
      <TextField v-model="form.BaseURL" label="OpenAI API base URL" required autocomplete="off" spellcheck="false" placeholder="https://api.openai.com/v1" description="Of OpenAI or any compatible server, such as OpenRouter, Ollama or vLLM" />
      <TextField v-model="form.APIKey" label="API key" type="password" autocomplete="new-password" spellcheck="false" :placeholder="keepsKey ? 'Saved, enter a new one to replace it' : 'sk-...'" :description="data.HasKey && !keepsKey ? 'The saved key is only used for the previous server, so enter the one of this server' : 'Leave it empty if the server needs none'" />
      <TextField v-model="form.Model" label="Model" :required="form.Enabled" maxlength="200" autocomplete="off" spellcheck="false" description="The name as the server knows it. Saving sends a short test message to it" />
      <SelectField v-model="form.Language" label="Language of the analysis" :options="languages" />
    </div>
    <SwitchField v-model="form.MaskClientIPs" label="Mask client addresses" description="Only sends the network of a client, such as 203.0.113.0/24" />
    <Notice kind="warning">An event is sent to {{ server?.host || 'this server' }}, with the host, path, query, headers and body of its latest requests. Cookies, passwords and tokens are hidden before, but other personal data in a request is not.<template v-if="unencrypted"> The connection is not encrypted, so only use it in your own network.</template></Notice>
    <template v-if="data.HasKey" #actions><ActionButton variant="destructive-soft" :action="removeKey">Remove API key</ActionButton></template>
  </FormCard>
</template>
