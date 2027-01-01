<script setup lang="ts">
import { GlobeIcon, ServerIcon, UserKeyIcon } from '@lucide/vue'
import { computed, reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Button } from '@/components/ui/button'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

const base = '/api/sso/zorxauth'
const gateway = reactive({ gatewayEnabled: false, gatewayPort: 5489 as number | string })
const { data: gatewayState, error: gatewayError, reload: reloadGateway } = useResource(async () => {
  const state = await api.get<{ gatewayEnabled: boolean, isRunning: boolean, gatewayPort: number }>(`${base}/gateway`)
  Object.assign(gateway, { gatewayEnabled: state.gatewayEnabled, gatewayPort: state.gatewayPort || 5489 })
  return state
})
async function saveGateway() {
  if (!await run(() => api.post(`${base}/gateway`, gateway), 'Gateway updated')) return
  // The gateway takes a moment to start or stop
  await new Promise(resolve => setTimeout(resolve, 500))
  await reloadGateway()
}
async function logoutAll() {
  if (await confirm({ title: 'Log out all users?', description: 'Everyone has to log in again.', action: 'Log out all users' }))
    await run(() => api.post(`${base}/users/logoutAll`), 'All users are logged out')
}

const defaults = {
  ssoRedirectURL: '',
  ssoSessionSetURL: '',
  cookieName: 'zr_xauth_session',
  cookieDuration: 3600 as number | string,
  cookieDurationRememberMe: 604800 as number | string,
  enableRateLimit: false,
  rateLimitPerIp: 60 as number | string,
  useExpotentialBackoff: false,
  userIdHeader: 'Remote-User-Id',
  groupIdHeader: 'Remote-Group-Id',
  groupNameHeader: 'Remote-Group-Name',
}
const form = reactive({ ...defaults })
const { data, error, reload } = useResource(async () => {
  const saved = await api.get<Partial<typeof defaults>>(`${base}/provider`)
  for (const key of Object.keys(defaults) as (keyof typeof defaults)[]) Object.assign(form, { [key]: saved[key] || defaults[key] })
  return true
})
const logoutUrl = computed(() => `${form.ssoRedirectURL.trim().replace(/\/$/, '') || 'https://auth.example.com'}/logout`)
async function save() {
  const done = await run(async () => {
    if (!/^https?:\/\//i.test(form.ssoRedirectURL.trim())) throw new Error('The login address has to start with http:// or https://')
    await api.post(`${base}/provider`, Object.fromEntries(Object.entries(form).map(([key, value]) => {
      const fallback = defaults[key as keyof typeof defaults]
      if (typeof fallback === 'number') return [key, Math.trunc(Number(value)) || fallback]
      return [key, typeof value === 'string' ? value.trim() : value]
    })))
  }, 'Connector Auth settings updated')
  if (done) reload()
}
async function clear() {
  if (!await confirm({ title: 'Clear the Connector Auth settings?', description: 'The users and group policies are kept.', action: 'Clear settings' })) return
  if (await run(() => api.delete(`${base}/provider`), 'Connector Auth settings cleared')) reload()
}
const headers = [
  ['X-Auth-Method', 'connector_sso'],
  ['Remote-User, Remote-Name', 'Username'],
  ['Remote-Email', 'Email, if the user has one'],
  ['Remote-User-Id', 'User ID. It stays the same when the user is renamed, so use it to link app accounts.'],
  ['Remote-Group-Id', 'Group policy ID, if one is assigned'],
  ['Remote-Group-Name, Remote-Groups', 'Group policy name, if one is assigned'],
]
</script>

<template>
  <FlowStrip
    label="Visitors without a session log in first"
    :nodes="[
      { icon: GlobeIcon, title: 'Visitor', note: 'opens one of your hosts' },
      { icon: UserKeyIcon, title: 'Login gateway', note: form.ssoRedirectURL || 'no login address yet', active: true },
      { icon: ServerIcon, title: 'Upstream', note: 'gets the user in headers' },
    ]"
  />
  <Columns>
    <SectionCard title="Login gateway" description="The login page of the user system built into Connector.">
      <template #action>
        <StatusBadge v-if="gatewayState" :variant="gatewayState.gatewayEnabled && gatewayState.isRunning ? 'success' : 'secondary'">
          {{ !gatewayState.gatewayEnabled ? 'Disabled' : gatewayState.isRunning ? `Running on port ${gatewayState.gatewayPort}` : 'Stopped' }}
        </StatusBadge>
      </template>
      <Notice v-if="gatewayError" kind="error">{{ gatewayError }}</Notice>
      <SwitchField v-model="gateway.gatewayEnabled" label="Enable the gateway" description="Sessions stay active until they expire, even when it is disabled" />
      <TextField v-model="gateway.gatewayPort" type="number" min="1" max="65535" label="Port" description="The login host follows if you change it" />
      <details class="text-sm">
        <summary class="cursor-pointer font-medium">How to set it up</summary>
        <ol class="mt-2 flex list-decimal flex-col gap-2 pl-5">
          <li>Enable the gateway.</li>
          <li><RouterLink class="underline" :to="{ path: '/hosts/new', query: { target: `localhost:${gateway.gatewayPort}` } }">Add a host</RouterLink> for the login domain, such as auth.example.com, with the target localhost:{{ gateway.gatewayPort }}.</li>
          <li>Enter the login domain as login address under Login behavior, such as https://auth.example.com.</li>
          <li>Create users, and select Connector Auth in the Security tab of your hosts.</li>
        </ol>
        <p class="mt-3">To log out, users open <code>{{ logoutUrl }}</code> and select Logout from All Services. Add a link to it in your app.</p>
      </details>
      <template #footer>
        <ActionButton :disabled="!gatewayState" :action="saveGateway">Save</ActionButton>
        <Button variant="warning" @click="logoutAll">Log out all users</Button>
      </template>
    </SectionCard>

    <SectionCard title="Login behavior">
      <Notice v-if="error" kind="error">{{ error }}</Notice>
      <TextField v-model="form.ssoRedirectURL" label="Login address" placeholder="https://auth.example.com" description="Visitors without a session are sent here" />
      <details>
        <summary class="cursor-pointer text-sm font-medium">Advanced options</summary>
        <div class="mt-4 flex flex-col gap-5">
          <TextField v-model="form.ssoSessionSetURL" label="Session set URL" placeholder="/.wellknown/zorxauth/session/set" description="Called after a login to set the session" />
          <TextField v-model="form.cookieName" label="Cookie name" :placeholder="defaults.cookieName" />
          <div class="grid gap-5 @sm:grid-cols-2">
            <TextField v-model="form.cookieDuration" type="number" min="60" label="Session (seconds)" description="3600 (1 hour) by default" />
            <TextField v-model="form.cookieDurationRememberMe" type="number" min="60" label="Session with Remember me (seconds)" description="604800 (7 days) by default" />
          </div>
          <SwitchField v-model="form.enableRateLimit" label="Limit login attempts" description="Protects against guessing passwords" />
          <TextField v-if="form.enableRateLimit" v-model="form.rateLimitPerIp" type="number" min="1" label="Attempts per minute for each IP" />
          <SwitchField v-model="form.useExpotentialBackoff" label="Exponential backoff" description="Wait longer after each failed attempt" />
          <div class="grid gap-5 @lg:grid-cols-3">
            <TextField v-model="form.userIdHeader" label="User ID header" maxlength="64" :placeholder="defaults.userIdHeader" />
            <TextField v-model="form.groupIdHeader" label="Group ID header" maxlength="64" :placeholder="defaults.groupIdHeader" />
            <TextField v-model="form.groupNameHeader" label="Group name header" maxlength="64" :placeholder="defaults.groupNameHeader" />
          </div>
        </div>
      </details>
      <details class="text-sm">
        <summary class="cursor-pointer font-medium">Headers sent to the upstream</summary>
        <p class="text-muted-foreground mt-2">Values that the client sent under these names are removed first. Paths with a login exception get none of them.</p>
        <dl class="mt-2 grid gap-x-4 gap-y-1 sm:grid-cols-[auto_1fr]">
          <template v-for="[name, value] in headers" :key="name">
            <dt class="font-mono text-xs leading-5">{{ name }}</dt><dd class="text-muted-foreground">{{ value }}</dd>
          </template>
        </dl>
      </details>
      <template #footer>
        <ActionButton :disabled="!data" :action="save">Save</ActionButton>
        <Button variant="destructive-soft" @click="clear">Clear</Button>
      </template>
    </SectionCard>
  </Columns>
</template>
