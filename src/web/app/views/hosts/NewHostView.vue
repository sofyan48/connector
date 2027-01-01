<script setup lang="ts">
import { BadgeCheckIcon, ContainerIcon, GlobeIcon, ServerIcon, ShieldCheckIcon, SlidersHorizontalIcon } from '@lucide/vue'
import { computed, reactive, ref, useTemplateRef } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import FlowStrip from '@/components/common/FlowStrip.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import BanAttackers from '@/components/hosts/BanAttackers.vue'
import CredentialList from '@/components/hosts/CredentialList.vue'
import DockerPicker from '@/components/hosts/DockerPicker.vue'
import NewHostHelp from '@/components/hosts/NewHostHelp.vue'
import TargetFields from '@/components/hosts/TargetFields.vue'
import WafRules from '@/components/hosts/WafRules.vue'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { Credential, WAFRule } from '@/lib/proxy'
import { hostPath, mitigationActions, splitList, splitTarget } from '@/lib/proxy'
import { useAccessStore } from '@/stores/access'
import { useAcmeStore } from '@/stores/acme'
import { useHostsStore } from '@/stores/hosts'
import { useIngressStore } from '@/stores/ingress'

const router = useRouter()
const route = useRoute()
const pending = ref(false)
const pickerOpen = ref(false)
const advancedOpen = ref(false)
const formElement = useTemplateRef('formElement')

const emptyForm = () => ({
  names: '',
  address: '',
  tls: false,
  skipVerify: false,
  tags: '',
  detectThreats: false,
  banAttackers: false,
  access: 'default',
  bauth: false,
  rate: false,
  ratenum: 100 as number | string,
  blockCommonExploits: false,
  blockAICrawlers: false,
  mitigationAction: 0,
  bypassGlobalTLS: false,
  enableConnectSupport: false,
  stickysess: false,
  enableUtm: true,
  utmURI: '',
  skipOriginCheck: true,
  enableWebSocket: true,
  websocketTimeout: 0 as number | string,
  enableTimeoutRefreshOnActivity: true,
  disableLog: false,
  dStatisticCollection: false,
})
const form = reactive(emptyForm())
if (typeof route.query.target === 'string') form.address = route.query.target
const credentials = ref<Credential[]>([])
const wafRules = ref<WAFRule[]>([])

const access = useAccessStore()
const acme = useAcmeStore()
const hosts = useHostsStore()
const ingress = useIngressStore()
access.load()
ingress.load()
const { data: docker } = useResource(() => api.get<boolean>('/api/docker/available'))
const name = computed(() => splitList(form.names)[0] ?? '')

const preview = computed(() => [
  { icon: GlobeIcon, title: 'Visitor', note: name.value || 'mydomain.com' },
  {
    icon: ShieldCheckIcon,
    title: 'Connector',
    note: [ingress.tls ? 'HTTPS' : 'HTTP', form.bauth && 'login', form.blockCommonExploits && 'exploits blocked', form.detectThreats && 'threats detected', form.rate && 'rate limit'].filter(Boolean).join(', '),
    active: true,
  },
  { icon: ServerIcon, title: 'Upstream', note: form.address ? `${form.address}${form.tls ? ', TLS' : ''}` : '192.168.0.101:8000' },
])

async function validateWaf(rules: WAFRule[]) {
  await api.post('/api/proxy/waf/validate', { rules: JSON.stringify(rules) })
  wafRules.value = rules
}

async function create() {
  if (form.bauth && !credentials.value.length) {
    advancedOpen.value = true
    return void toast.error('Add at least one credential for the login')
  }
  // Pressing Enter in the address field gets here before its check is done
  const { target, tls = form.tls } = splitTarget(form.address)
  pending.value = true
  const created = await run(() => hosts.add({
    rootname: splitList(form.names).join(','),
    ep: target,
    tls,
    tlsval: form.skipVerify,
    bpwsorg: form.skipOriginCheck,
    bypassGlobalTLS: form.bypassGlobalTLS,
    enableConnectSupport: form.enableConnectSupport,
    bauth: form.bauth,
    cred: JSON.stringify(credentials.value),
    rate: form.rate,
    ratenum: form.ratenum || 100,
    access: form.access,
    stickysess: form.stickysess,
    tags: splitList(form.tags).join(','),
    enableUtm: form.enableUtm,
    utmURI: form.utmURI.trim(),
    disableLog: form.disableLog,
    dStatisticCollection: form.disableLog || form.dStatisticCollection,
    blockCommonExploits: form.blockCommonExploits,
    blockAICrawlers: form.blockAICrawlers,
    mitigationAction: form.mitigationAction,
    wafRules: JSON.stringify(wafRules.value),
    detectThreats: form.detectThreats,
    banAttackers: form.detectThreats && form.banAttackers,
    disableWebSocket: !form.enableWebSocket,
    websocketTimeout: Math.max(Math.trunc(Number(form.websocketTimeout)) || 0, 0),
    enableTimeoutRefreshOnActivity: form.enableTimeoutRefreshOnActivity,
  }))
  pending.value = false
  if (!created) return

  const domains = splitList(form.names)
  const path = hostPath(name.value)
  toast.success('Host added', { action: { label: 'Open', onClick: () => router.push(path) } })
  // Ready for the next host
  Object.assign(form, emptyForm())
  credentials.value = []
  wafRules.value = []
  advancedOpen.value = false
  formElement.value?.querySelector('input')?.focus()

  if (ingress.tls && !domains.some(domain => domain.includes('*'))
    && await confirm({ title: 'Request a certificate?', description: `Connector can get a certificate for ${domains.join(', ')} from your preferred CA now.`, action: 'Request certificate', destructive: false })) {
    toast.info('Requesting the certificate. This can take a few minutes.')
    await run(() => acme.requestCertificate(domains), 'Certificate installed')
  }
}

function pick(container: string, target: string) {
  form.names = container
  form.address = target
}
</script>

<template>
  <PageHeader title="New Proxy Rule" description="Add more proxy rules to serve more sites from their own domain or subdomain." />

  <div class="grid items-start gap-5 *:min-w-0 lg:grid-cols-[minmax(0,2.2fr)_minmax(0,1fr)]">
    <div class="flex flex-col gap-5 max-lg:contents">
      <form id="new-host" ref="formElement" class="flex flex-col gap-5" @submit.prevent="create">
        <SectionCard title="Domain and target">
          <template v-if="docker" #action>
            <Button type="button" variant="outline" size="sm" @click="pickerOpen = true">
              <ContainerIcon data-icon="inline-start" /> Pick from Docker
            </Button>
          </template>
          <TextField v-model="form.names" label="Matching keyword / domain" required autofocus placeholder="mydomain.com" class="font-mono">
            Subdomains and wildcards are supported, such as s1.mydomain.com or *.test.mydomain.com. Separate aliases with commas.
          </TextField>
          <TargetFields v-model:address="form.address" v-model:tls="form.tls" v-model:skip-verify="form.skipVerify" label="Target IP address or domain name with port" />
        </SectionCard>

        <SectionCard title="Advanced settings" description="Everything here can also be changed later">
          <template #action>
            <Button type="button" variant="outline" size="sm" :aria-expanded="advancedOpen" @click="advancedOpen = !advancedOpen">{{ advancedOpen ? 'Hide' : 'Show' }}</Button>
          </template>
          <template v-if="advancedOpen" #default>
            <SwitchField v-model="form.stickysess" label="Sticky session" description="Keep sending a client to the same upstream, once there is more than one" />
            <SwitchField v-model="form.enableUtm" label="Uptime monitor" description="Check the upstream and switch to another if it is offline" />
            <TextField v-if="form.enableUtm" v-model="form.utmURI" label="Health check path (optional)" placeholder="/" autocomplete="off" description="Such as /identity for Plex, or /healthz" />
            <TextField v-model="form.tags" label="Tags" placeholder="mediaserver, management" description="Separate tags with commas" />
          </template>
        </SectionCard>
        <template v-if="advancedOpen">
          <SectionCard title="Security">
            <section class="flex flex-col gap-5">
              <h3 class="text-base font-semibold">WAF</h3>
              <SwitchField v-model="form.blockCommonExploits" label="Block common exploits" description="Detect SQL injection, XSS, path traversal and similar requests" />
              <SwitchField v-model="form.blockAICrawlers" label="Block AI and crawlers" description="Block known crawlers and automated agents" />
              <SelectField v-model="form.mitigationAction" label="Mitigation action" :options="mitigationActions" description="The response to a blocked request" />
              <div class="flex flex-col gap-2">
                <h4 class="text-sm font-medium">Custom rules</h4>
                <WafRules :rules="wafRules" :save="validateWaf" />
              </div>
            </section>
            <section class="flex flex-col gap-5 border-t pt-5">
              <h3 class="text-base font-semibold">Threat detection</h3>
              <SwitchField v-model="form.detectThreats" label="Detect threats">
                Looks for attacks that passed the other checks, and for leaked data in responses. Does not block the requests. Findings are listed in <RouterLink to="/security-events">Security Events</RouterLink>. Exceptions are in the Security tab of the host.
              </SwitchField>
              <BanAttackers :model-value="form.detectThreats && form.banAttackers" :disabled="!form.detectThreats" @update:model-value="form.banAttackers = $event" />
            </section>
            <section class="flex flex-col gap-5 border-t pt-5">
              <h3 class="text-base font-semibold">Connections</h3>
              <SwitchField v-model="form.skipOriginCheck" label="Skip WebSocket origin check" description="Allow cross-origin WebSocket requests. Usually not a security concern." />
              <SwitchField v-model="form.enableWebSocket" label="Allow WebSocket" description="If off, WebSocket requests get error 403" />
              <template v-if="form.enableWebSocket">
                <TextField v-model="form.websocketTimeout" type="number" min="0" label="WebSocket timeout (seconds)" :description="form.enableTimeoutRefreshOnActivity ? 'Longest time without a message. 0 means 300 seconds.' : 'Longest lifetime of a connection. 0 means no limit.'" />
                <SwitchField v-model="form.enableTimeoutRefreshOnActivity" label="Refresh timeout on activity" description="Restart the WebSocket timeout with each message" />
              </template>
              <SwitchField v-model="form.bypassGlobalTLS" label="Allow plain HTTP access" description="Accept connections without TLS. Needs the HTTP server on port 80." />
              <SwitchField v-model="form.enableConnectSupport" label="HTTP CONNECT tunneling" description="Leave off unless you need forward-proxy tunneling" />
            </section>
          </SectionCard>
          <SectionCard title="Access control">
            <SelectField v-model="form.access" label="Access rule" :options="access.options" description="Filters visitors with the blacklist and whitelist of the rule" />
            <SwitchField v-model="form.bauth" label="Require Basic Auth" description="Visitors have to log in. Other login methods can be selected after the host is created." />
            <CredentialList v-if="form.bauth" v-model="credentials" />
            <SwitchField v-model="form.rate" label="Require rate limit" description="Requests over the limit get error 429" />
            <TextField v-if="form.rate" v-model="form.ratenum" type="number" min="1" max="1000" label="Requests per second for each IP" />
          </SectionCard>
          <SectionCard title="Logging">
            <SwitchField v-model="form.disableLog" label="Disable request logging" description="Recommended for sites with a lot of traffic. Also disables statistics." />
            <SwitchField v-if="!form.disableLog" v-model="form.dStatisticCollection" label="Disable statistics" description="Keep the request log, but collect no statistics" />
          </SectionCard>
        </template>
      </form>
      <NewHostHelp class="max-lg:order-last" />
    </div>

    <div class="flex flex-col gap-5 lg:sticky lg:top-8">
      <FlowStrip label="Your new rule" :nodes="preview" vertical>
        <p class="text-muted-foreground text-pretty">Point the DNS record of {{ name || 'the domain' }} to this server before you open it.</p>
        <Button type="submit" form="new-host" :disabled="pending">
          <Spinner v-if="pending" data-icon="inline-start" /> Save
        </Button>
      </FlowStrip>
      <SectionCard title="After you create it">
        <ul class="flex flex-col gap-3 [&_svg]:mt-0.5 [&_svg]:size-4.5 [&_svg]:shrink-0 [&_svg]:text-info">
          <li v-if="ingress.tls" class="flex gap-2.5"><BadgeCheckIcon /> Connector asks if you want a certificate for the domain.</li>
          <li class="flex gap-2.5"><SlidersHorizontalIcon /> Open the host to add more upstreams, headers or a login.</li>
        </ul>
      </SectionCard>
    </div>
  </div>
  <DockerPicker v-model:open="pickerOpen" @pick="pick" />
</template>
