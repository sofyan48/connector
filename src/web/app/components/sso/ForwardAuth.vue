<script setup lang="ts">
import { reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Button } from '@/components/ui/button'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { splitList } from '@/lib/proxy'

const path = '/api/sso/forward-auth'
const form = reactive({
  address: '',
  responseHeaders: '',
  responseClientHeaders: '',
  requestHeaders: '',
  requestIncludedCookies: '',
  requestExcludedCookies: '',
  requestIncludeBody: false,
  useXOriginalHeaders: false,
  ignoredPaths: '',
})
type Key = keyof typeof form
const { data, error, reload } = useResource(async () => {
  const saved = await api.get<Partial<Record<Key, string | string[] | boolean | null>>>(path)
  for (const key of Object.keys(form) as Key[]) {
    const value = saved[key]
    Object.assign(form, { [key]: typeof form[key] === 'boolean' ? value === true : Array.isArray(value) ? value.join(',') : value ?? '' })
  }
  return true
})
const save = () => run(() => api.post(path, form), 'Forward Auth settings updated')
async function clear() {
  if (!await confirm({ title: 'Clear the Forward Auth settings?', description: 'Hosts that use Forward Auth cannot check logins until it is set up again.', action: 'Clear settings' })) return
  if (await run(() => api.delete(path), 'Forward Auth settings cleared')) reload()
}

const bulk = reactive({ path: '', target: '', tls: false })
type BulkResult = Record<'created' | 'removed' | 'skipped' | 'conflicts' | 'failed', string[] | null>
const result = ref<BulkResult>()
const resultLabels = { created: 'Created', removed: 'Removed', skipped: 'Already up to date', conflicts: 'Conflicts, left untouched', failed: 'Failed' } as const
async function applyBulk(action: 'add' | 'remove') {
  result.value = undefined
  await run(async () => {
    const matchingPath = bulk.path.trim() || splitList(form.ignoredPaths)[0]
    if (!matchingPath) throw new Error('Enter the path')
    if (!bulk.target.trim()) throw new Error('Enter the address of the outpost')
    result.value = await api.post<BulkResult>('/api/proxy/vdir/bulkForwardAuth', { action, path: matchingPath, domain: bulk.target.trim(), reqTLS: bulk.tls, skipValid: false })
  }, 'Virtual directories updated')
}
</script>

<template>
  <Columns>
    <SectionCard title="Forward Auth" description="Asks an authorization server about each request. The request goes on when the server answers with 200 to 299, otherwise the visitor gets the answer of the server.">
      <Notice v-if="error" kind="error">{{ error }}</Notice>
      <p class="text-muted-foreground text-sm [&_a]:underline">
        Works with <a href="https://www.authelia.com" target="_blank" rel="noopener noreferrer">Authelia</a>,
        <a href="https://goauthentik.io/" target="_blank" rel="noopener noreferrer">Authentik</a>,
        <a href="https://oauth2-proxy.github.io/oauth2-proxy/" target="_blank" rel="noopener noreferrer">OAuth2 Proxy</a> and others.
      </p>
      <TextField v-model="form.address" label="Address" placeholder="http://127.0.0.1:9091/authz/forward-auth">
        Full URL of the Forward Auth endpoint. For Authentik in single application mode, also set the ignored paths and add the callback virtual directory.
      </TextField>
      <details>
        <summary class="cursor-pointer text-sm font-medium">Advanced options</summary>
        <div class="mt-4 flex flex-col gap-5">
          <TextField v-model="form.responseHeaders" label="Response headers" placeholder="Remote-User,Remote-Groups,Remote-Email,Remote-Name" description="Copied from the authorization server to the request for the upstream. None if empty." />
          <TextField v-model="form.responseClientHeaders" label="Response client headers" placeholder="Set-Cookie,WWW-Authenticate" description="Copied from the authorization server to the response for the client. None if empty." />
          <TextField v-model="form.requestHeaders" label="Request headers" placeholder="Accept,X-Requested-With,Cookie,Authorization,Proxy-Authorization" description="Copied from the request to the authorization server. All if empty, which is recommended." />
          <TextField v-model="form.requestIncludedCookies" label="Included cookies" placeholder="authelia_session,another_session" description="Cookies sent to the authorization server, case sensitive. All if empty." />
          <TextField v-model="form.requestExcludedCookies" label="Excluded cookies" placeholder="authelia_session,another_session" description="Cookies kept from the upstream, case sensitive. None if empty." />
          <SwitchField v-model="form.requestIncludeBody" label="Send the request body" description="Include the body of the request for the authorization server. Usually not needed. Requests with a body over 10 MB are rejected." />
          <SwitchField v-model="form.useXOriginalHeaders" label="Use X-Original-* headers" description="For servers that do not use the X-Forwarded-* headers. A 401 answer with a Location header becomes a 302 redirect." />
          <TextField v-model="form.ignoredPaths" label="Ignored paths" placeholder="/outpost.goauthentik.io">
            Path prefixes without any login check, separated by commas. Only list paths that may be public. For Authentik in single application mode, use <code>/outpost.goauthentik.io</code>.
          </TextField>
        </div>
      </details>
      <template #footer>
        <ActionButton :disabled="!data" :action="save">Save</ActionButton>
        <Button variant="destructive-soft" @click="clear">Clear</Button>
      </template>
    </SectionCard>

    <SectionCard title="Callback virtual directory" description="In single application mode, each host needs a virtual directory that leads to the outpost. Add it to every host with Forward Auth, or remove it from the hosts without. Directories with other settings are never changed.">
      <TextField v-model="bulk.path" label="Path" :placeholder="splitList(form.ignoredPaths)[0] ?? '/outpost.goauthentik.io'" description="The first ignored path if empty" />
      <TextField v-model="bulk.target" label="Outpost address" placeholder="10.0.0.6:9000/outpost.goauthentik.io" />
      <SwitchField v-model="bulk.tls" label="Outpost uses TLS" />
      <dl v-if="result" class="flex flex-col gap-1 text-sm">
        <template v-for="(label, key) in resultLabels" :key="key">
          <div v-if="result[key]?.length" class="flex gap-2"><dt class="font-medium">{{ label }}:</dt><dd>{{ result[key].join(', ') }}</dd></div>
        </template>
        <p v-if="!Object.keys(resultLabels).some(key => result![key as keyof BulkResult]?.length)">No matching host.</p>
      </dl>
      <template #footer>
        <ActionButton variant="outline" :action="() => applyBulk('add')">Add to hosts with Forward Auth</ActionButton>
        <ActionButton variant="destructive-soft" :action="() => applyBulk('remove')">Remove from other hosts</ActionButton>
      </template>
    </SectionCard>
  </Columns>
</template>
