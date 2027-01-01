<script setup lang="ts">
import { CircleQuestionMarkIcon, CornerUpRightIcon, FileQuestionMarkIcon, HouseIcon, ServerIcon, UnplugIcon, WaypointsIcon } from '@lucide/vue'
import { computed, reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import ThreatDetection from '@/components/hosts/ThreatDetection.vue'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { Upstream } from '@/lib/proxy'
import { checkTarget } from '@/lib/proxy'

const options = [
  { value: 0, icon: ServerIcon, label: 'Static web server', description: 'Show the files of the built-in web server' },
  { value: 1, icon: WaypointsIcon, label: 'Reverse proxy', description: 'Send the request to another server' },
  { value: 2, icon: CornerUpRightIcon, label: 'Redirect', description: 'Send the visitor to another address' },
  { value: 3, icon: FileQuestionMarkIcon, label: '404 Not Found', description: 'Answer with an error page' },
  { value: 4, icon: UnplugIcon, label: 'Close the connection', description: 'Do not answer at all' },
]
const form = reactive({ option: 0, target: '', tls: false, redirect: '' })
const webServer = ref('127.0.0.1:5487')

const { data, error, reload } = useResource(async () => {
  const [root, status] = await Promise.all([
    api.post<{ DefaultSiteOption: number, DefaultSiteValue: string, ActiveOrigins: Upstream[] | null }>('/api/proxy/list', { type: 'root' }),
    api.get<{ ListeningPort: number }>('/api/webserv/status'),
  ])
  webServer.value = `127.0.0.1:${status.ListeningPort}`
  const origin = root.ActiveOrigins?.[0]
  Object.assign(form, {
    option: root.DefaultSiteOption,
    target: origin?.OriginIpOrDomain ?? root.DefaultSiteValue,
    tls: origin?.RequireTLS ?? false,
    redirect: root.DefaultSiteOption === 2 ? root.DefaultSiteValue : '',
  })
  return true
})

async function detect() {
  const { target, tls } = await checkTarget(form.target)
  form.target = target
  if (tls !== undefined) form.tls = tls
}
async function save() {
  await run(async () => {
    const target = form.target.trim()
    const redirect = form.redirect.trim()
    if (form.option === 1 && !target) throw new Error('Enter the target')
    if (form.option === 2 && !/^https?:\/\//.test(redirect)) throw new Error('The redirect address has to start with http:// or https://')
    await api.post('/api/proxy/add', {
      type: 'root',
      tls: form.option === 1 && form.tls,
      ep: form.option === 1 ? target : webServer.value,
      defaultSiteOpt: form.option,
      defaultSiteVal: form.option === 1 ? target : form.option === 2 ? redirect : '',
    })
    await reload()
  }, 'Default site updated')
}

const flow = computed(() => {
  const option = options.find(({ value }) => value === form.option)!
  const notes = [webServer.value, form.target || 'no target yet', form.redirect || 'no address yet', 'an error page', 'no answer']
  return [
    { icon: CircleQuestionMarkIcon, title: 'Unknown host', note: 'no rule matches' },
    { icon: HouseIcon, title: 'Default Site', note: 'decides what happens', active: true },
    { icon: option.icon, title: option.label, note: notes[form.option] },
  ]
})
</script>

<template>
  <PageHeader title="Default Site" description="What visitors see when they ask for a host that Connector does not know." />
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <FlowStrip label="Where these requests go" :nodes="flow" />
  <SectionCard title="Response to unknown hosts">
    <RadioGroup v-model="form.option" class="gap-3.5 @md:grid-cols-2 @3xl:grid-cols-3 @5xl:grid-cols-5">
      <Label v-for="option in options" :key="option.value" class="flex cursor-pointer flex-col items-stretch gap-3.5 rounded-xl border-2 p-4.5 leading-normal" :class="form.option === option.value ? 'border-chart-1 bg-info-soft' : 'hover:border-chart-5'">
        <span class="text-info flex items-start justify-between">
          <component :is="option.icon" class="size-6" :stroke-width="1.8" />
          <RadioGroupItem :value="option.value" />
        </span>
        <span class="flex flex-col gap-1">
          <span class="text-[0.9375rem] font-semibold">{{ option.label }}</span>
          <span class="text-muted-foreground text-[0.8125rem] font-normal">{{ option.description }}</span>
        </span>
      </Label>
    </RadioGroup>
    <template v-if="form.option === 1">
      <div class="grid items-start gap-5 @2xl:grid-cols-2">
        <TextField v-model="form.target" label="Target" placeholder="192.168.0.100:80" class="font-mono" @change="detect" />
        <SwitchField v-model="form.tls" label="Target uses TLS" />
      </div>
    </template>
    <TextField v-if="form.option === 2" v-model="form.redirect" label="Redirect to" placeholder="https://example.com" class="font-mono" />
    <template #footer>
      <ActionButton :disabled="!data" :action="save">Save</ActionButton>
      <Button variant="outline" @click="reload">Reset</Button>
    </template>
  </SectionCard>
  <ThreatDetection host="/" />
</template>
