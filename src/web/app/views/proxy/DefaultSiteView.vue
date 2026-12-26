<script setup lang="ts">
import { reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Button } from '@/components/ui/button'
import { Field, FieldContent, FieldDescription, FieldLabel } from '@/components/ui/field'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import type { Upstream } from '@/lib/proxy'
import { checkTarget } from '@/lib/proxy'

const options = [
  { value: 0, label: 'Static web server', description: 'Show the files of the built-in web server' },
  { value: 1, label: 'Reverse proxy', description: 'Send the request to another server' },
  { value: 2, label: 'Redirect', description: 'Send the visitor to another address' },
  { value: 3, label: '404 Not Found', description: 'Answer with an error page' },
  { value: 4, label: 'Close the connection', description: 'Do not answer at all' },
]
const form = reactive({ option: 0, target: '', tls: false, redirect: '' })
let webServer = '127.0.0.1:5487'

const { data, error, reload } = useResource(async () => {
  const [root, status] = await Promise.all([
    api.post<{ DefaultSiteOption: number, DefaultSiteValue: string, ActiveOrigins: Upstream[] | null }>('/api/proxy/list', { type: 'root' }),
    api.get<{ ListeningPort: number }>('/api/webserv/status'),
  ])
  webServer = `127.0.0.1:${status.ListeningPort}`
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
      ep: form.option === 1 ? target : webServer,
      defaultSiteOpt: form.option,
      defaultSiteVal: form.option === 1 ? target : form.option === 2 ? redirect : '',
    })
    await reload()
  }, 'Default site updated')
}
</script>

<template>
  <PageHeader title="Default Site" description="What visitors see when they ask for a host that Connector does not know." />
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <SectionCard title="Response to unknown hosts">
    <RadioGroup v-model="form.option" class="items-start gap-5 @2xl:grid-cols-2">
      <Field v-for="option in options" :key="option.value" orientation="horizontal">
        <RadioGroupItem :id="`option-${option.value}`" :value="option.value" />
        <FieldContent>
          <FieldLabel :for="`option-${option.value}`">{{ option.label }}</FieldLabel>
          <FieldDescription>{{ option.description }}</FieldDescription>
        </FieldContent>
      </Field>
    </RadioGroup>
    <template v-if="form.option === 1">
      <div class="grid items-start gap-5 @2xl:grid-cols-2">
        <TextField v-model="form.target" label="Target" placeholder="192.168.0.100:80" @change="detect" />
        <SwitchField v-model="form.tls" label="Target uses TLS" />
      </div>
    </template>
    <TextField v-if="form.option === 2" v-model="form.redirect" label="Redirect to" placeholder="https://example.com" />
    <template #footer>
      <ActionButton :disabled="!data" :action="save">Save</ActionButton>
      <Button variant="ghost" @click="reload">Reset</Button>
    </template>
  </SectionCard>
</template>
