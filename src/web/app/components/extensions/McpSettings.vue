<script setup lang="ts">
import { CircleAlertIcon, CircleCheckIcon, CircleDashedIcon } from '@lucide/vue'
import { computed, reactive, ref, watch } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Disclosure from '@/components/common/Disclosure.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Spinner } from '@/components/ui/spinner'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api, errorMessage } from '@/lib/api'
import type { McpPlan, McpState, McpUser } from '@/lib/mcpSetup'
import { cleanDomain, domainOf, mcpParams, planProblem, setupSteps } from '@/lib/mcpSetup'
import { useAcmeStore } from '@/stores/acme'
import { useIngressStore } from '@/stores/ingress'

/** All settings of MCP. Access tokens need nothing else. Only signing in with a password also needs hosts, certificates and a login page, which saving adds. */
const props = defineProps<{ state: McpState }>()
const emit = defineEmits<{ saved: [] }>()

const acme = useAcmeStore()
const ingress = useIngressStore()
ingress.load()
const { error: acmeError } = useResource(() => acme.load())

const form = reactive({
  enabled: false,
  mask: true,
  port: '' as number | string,
  login: false,
  domain: '',
  loginDomain: '',
  username: '',
  password: '',
  email: '',
  certificates: true,
})
// Not for every reload, as creating a token would undo what is not saved yet
watch(() => JSON.stringify([props.state.Settings, props.state.Hosts]), () => {
  const { Enabled, Port, MaskClientIPs, OAuth } = props.state.Settings
  Object.assign(form, { enabled: Enabled, mask: MaskClientIPs, port: Port, login: OAuth.Enabled, domain: domainOf(props.state) })
}, { immediate: true })

const { data: login, error: loginError, reload: reloadLogin } = useResource(async () => {
  const [users, provider, gateway] = await Promise.all([
    api.get<McpUser[] | null>('/api/sso/zorxauth/users/list'),
    api.get<{ ssoRedirectURL: string }>('/api/sso/zorxauth/provider'),
    api.get<{ gatewayEnabled: boolean, isRunning: boolean }>('/api/sso/zorxauth/gateway'),
  ])
  const address = URL.parse(provider.ssoRedirectURL)
  // Other hosts may use this login page, so it is kept. Signing in to MCP needs https.
  const ready = address?.protocol === 'https:'
  if (!ready && !form.loginDomain) form.loginDomain = address?.hostname ?? ''
  return { users: users?.length ?? 0, ready, address: provider.ssoRedirectURL, running: gateway.gatewayEnabled && gateway.isRunning }
})

const address = computed(() => {
  const domain = domainOf(props.state)
  return domain && `https://${domain}${props.state.Path}`
})
const target = computed(() => `localhost:${props.state.Settings.Port}`)
const domain = computed(() => cleanDomain(form.domain))
const needsLoginPage = computed(() => login.value?.ready === false)
const needsUser = computed(() => login.value?.users === 0)
const canCertify = computed(() => ingress.tls === true)
const plan = computed<McpPlan>(() => ({
  domain: domain.value,
  loginDomain: needsLoginPage.value ? cleanDomain(form.loginDomain) : '',
  newUser: needsUser.value ? { username: form.username, password: form.password } : undefined,
  certificates: canCertify.value && form.certificates,
  email: form.email,
}))
/** Whether saving has to set up more than the settings themselves */
const needsSetup = computed(() => {
  const { Enabled, OAuth } = props.state.Settings
  return form.enabled && form.login && (!Enabled || !OAuth.Enabled || domain.value !== domainOf(props.state) || needsUser.value || needsLoginPage.value || login.value?.running === false)
})

const problem = ref('')
const progress = ref<{ title: string, state: 'waiting' | 'running' | 'done' | 'failed', error?: string }[]>([])
const saving = ref(false)
watch(form, () => {
  problem.value = ''
  if (!saving.value) progress.value = []
})

function findProblem() {
  if (needsLoginPage.value && !plan.value.loginDomain) return 'Enter a domain for the login page, such as auth.example.com'
  return planProblem(plan.value, acme.email)
}
async function setUp(settings: McpState['Settings']) {
  const steps = setupSteps(plan.value, { ...props.state, Settings: settings }, props.state.Settings.Port)
  progress.value = steps.map(({ title }) => ({ title, state: 'waiting' }))
  for (const [index, step] of steps.entries()) {
    const row = progress.value[index]!
    row.state = 'running'
    try {
      await step.run()
      row.state = 'done'
    }
    catch (e) {
      Object.assign(row, { state: 'failed', error: errorMessage(e) })
      return
    }
  }
  progress.value = []
  form.password = ''
  reloadLogin()
  emit('saved')
}
async function save() {
  problem.value = needsSetup.value ? findProblem() : ''
  if (problem.value) return
  const { Settings } = props.state
  const settings = { ...Settings, Enabled: form.enabled, Port: Number(form.port), MaskClientIPs: form.mask }
  saving.value = true
  try {
    if (needsSetup.value) await setUp(settings)
    // Signing in can only be turned on by the setup
    else if (await run(() => api.post('/api/mcp/set', mcpParams({ ...settings, OAuth: { ...Settings.OAuth, Enabled: form.login && Settings.OAuth.Enabled } })), 'MCP settings updated')) emit('saved')
  }
  finally {
    saving.value = false
  }
}
</script>

<template>
  <SectionCard title="Settings">
    <SwitchField v-model="form.enabled" label="Enable MCP" :disabled="saving">
      <template v-if="address">Clients connect to <code>{{ address }}</code></template>
      <template v-else>Only reachable on this server. To use it from elsewhere, <RouterLink class="underline" :to="{ path: '/hosts/new', query: { target } }">add a host</RouterLink> with the target <code>{{ target }}</code></template>
    </SwitchField>
    <p v-if="address && (ingress.tls === false || (ingress.port && ingress.port !== 443))" class="text-warning text-sm">Claude needs HTTPS on port 443. <RouterLink class="underline" to="/ingress">Turn it on in Ingress</RouterLink></p>

    <SwitchField v-if="form.enabled" v-model="form.login" label="Sign in with username and password" description="Optional, access tokens work without it. It uses Connector Auth, which needs a login page and at least one user" :disabled="saving" />
    <fieldset v-if="form.enabled && form.login" :disabled="saving" class="border-border flex min-w-0 flex-col gap-5 border-l-2 pl-5">
      <Notice v-if="loginError || acmeError" kind="error">{{ loginError || acmeError }}</Notice>
      <TextField v-model="form.domain" label="MCP domain" autocomplete="off" spellcheck="false" placeholder="mcp.example.com" />
      <template v-if="login">
        <TextField v-if="needsLoginPage" v-model="form.loginDomain" label="Login page domain" autocomplete="off" spellcheck="false" placeholder="auth.example.com">
          Connector Auth is not set up yet, saving does this for you. Both domains need a DNS record that points to this server.
        </TextField>
        <div v-else class="flex flex-col gap-1 text-sm">
          <p class="font-medium">Login page</p>
          <p class="text-muted-foreground">{{ login.address }} <RouterLink class="underline" :to="{ path: '/sso', query: { tab: 'connector' } }">Connector Auth settings</RouterLink></p>
          <p v-if="!login.running" class="text-warning">Connector Auth is off, so nobody can sign in. Saving turns it on.</p>
        </div>
        <div v-if="needsUser" class="flex flex-col gap-2">
          <div class="grid gap-5 @md:grid-cols-2">
            <TextField v-model="form.username" label="First user" autocomplete="off" placeholder="Username" />
            <TextField v-model="form.password" type="password" label="Password" autocomplete="new-password" />
          </div>
          <p class="text-muted-foreground text-sm">There is no user yet. The admin account of this panel cannot sign in here.</p>
        </div>
        <div v-else class="flex flex-col gap-1 text-sm">
          <p class="font-medium">Users</p>
          <p class="text-muted-foreground">{{ login.users }} {{ login.users === 1 ? 'user' : 'users' }} in Connector Auth. The admin account of this panel cannot sign in here. <RouterLink class="underline" :to="{ path: '/sso', query: { tab: 'users' } }">Manage users</RouterLink></p>
        </div>
      </template>
      <SwitchField v-if="canCertify && needsSetup" v-model="form.certificates" label="Get certificates" description="If one is missing" />
      <TextField v-if="needsSetup && plan.certificates && acme.settings && !acme.email" v-model="form.email" type="email" label="Email for the certificates" placeholder="you@example.com" />
      <TextField v-if="state.Settings.OAuth.Enabled" :model-value="state.ClientID" readonly label="Client ID" description="Only needed if Claude asks for it" />
    </fieldset>

    <Disclosure title="Advanced">
      <fieldset :disabled="saving" class="mt-4 flex min-w-0 flex-col gap-5">
        <SwitchField v-model="form.mask" label="Mask client addresses" description="Hides the last part of visitor addresses from the AI client" />
        <TextField v-model="form.port" type="number" min="1" max="65535" label="Port" description="The MCP host follows if you change it" />
      </fieldset>
    </Disclosure>

    <ul v-if="progress.length" class="flex flex-col gap-2.5" aria-live="polite">
      <li v-for="step in progress" :key="step.title" class="flex items-start gap-2.5">
        <CircleCheckIcon v-if="step.state === 'done'" class="text-success size-4.5 shrink-0" aria-label="Done" />
        <Spinner v-else-if="step.state === 'running'" class="size-4.5 shrink-0" />
        <CircleAlertIcon v-else-if="step.state === 'failed'" class="text-destructive size-4.5 shrink-0" aria-label="Failed" />
        <CircleDashedIcon v-else class="text-muted-foreground size-4.5 shrink-0" aria-label="Waiting" />
        <div class="min-w-0">
          <p :class="{ 'text-muted-foreground': step.state === 'waiting' }">{{ step.title }}</p>
          <p v-if="step.state === 'running' && step.title.startsWith('Get a certificate')" class="text-muted-foreground">This can take a few minutes</p>
          <p v-if="step.error" class="text-destructive break-words">{{ step.error }}</p>
        </div>
      </li>
    </ul>
    <p v-if="problem" role="alert" class="text-destructive text-sm">{{ problem }}</p>
    <template #footer><ActionButton :disabled="form.enabled && form.login && !login" :action="save">Save</ActionButton></template>
  </SectionCard>
</template>
