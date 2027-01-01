<script setup lang="ts">
import { PencilIcon, PlusIcon, SendIcon, Trash2Icon, WebhookIcon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import { toast } from 'vue-sonner'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import IconTile from '@/components/common/IconTile.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

interface Channel { ID: string, Name: string, Type: string, Enabled: boolean, Events: string[], WebhookURL: string, TelegramChatID: string }
interface Delivery { Time: string, Error: string }
interface Settings { Enabled: boolean, UpstreamFailures: number, CooldownMinutes: number, LoginFailures: number, LoginWindowMinutes: number }

const events: Record<string, [string, string]> = {
  upstream: ['Upstream', 'Down or back online. Only for hosts with the uptime monitor enabled.'],
  certificate: ['Certificate', 'A renewal failed, or 14, 7, 3 and 1 days before it expires'],
  scanner: ['Scanner banned', 'Needs Scan Protection without preview. Further bans are summarized.'],
  threat: ['Threat detected', 'A serious finding of the threat detection of a host. Further ones are summarized.'],
  login: ['Admin login', 'Many failed logins, or a login from a new address'],
}
const settings = reactive<Record<keyof Settings, number | string | boolean>>({ Enabled: false, UpstreamFailures: '', CooldownMinutes: '', LoginFailures: '', LoginWindowMinutes: '' })
const { data, error, reload } = useResource(async () => {
  const result = await api.get<{ Settings: Settings, Channels: Channel[] | null, Deliveries: Record<string, Delivery | undefined> | null }>('/api/alert/get')
  Object.assign(settings, result.Settings)
  return result
})
async function saveSettings() {
  const values = Object.fromEntries(Object.entries(settings).map(([key, value]) => [key, key === 'Enabled' ? value : Number(value)]))
  if (await run(() => api.post('/api/alert/set', { settings: JSON.stringify(values) }), 'Alert settings updated')) await reload()
}

const open = ref(false)
const editing = ref<Channel>()
const form = reactive({ Name: '', Type: 'telegram', Enabled: true, Events: [] as string[], WebhookURL: '', TelegramBotToken: '', TelegramChatID: '' })
function edit(channel?: Channel) {
  editing.value = channel
  Object.assign(form, {
    Name: channel?.Name ?? '',
    Type: channel?.Type ?? 'telegram',
    Enabled: channel?.Enabled ?? true,
    Events: [...channel?.Events ?? Object.keys(events)],
    WebhookURL: channel?.WebhookURL ?? '',
    TelegramBotToken: '',
    TelegramChatID: channel?.TelegramChatID ?? '',
  })
  open.value = true
}
async function submit() {
  const done = await run(() => api.post('/api/alert/channel/set', { channel: JSON.stringify({ ID: editing.value?.ID ?? '', ...form }) }), data.value?.Settings.Enabled ? 'Channel saved' : 'Channel saved, but alerts are still turned off')
  if (done) reload()
  return done
}
async function test(channel: Channel) {
  await run(async () => {
    const delivery = await api.post<Delivery>('/api/alert/channel/test', { id: channel.ID }, 60_000)
    if (delivery.Error) throw new Error(`The test alert failed: ${delivery.Error}`)
    toast.success('Test alert sent')
  })
  await reload()
}
async function remove(channel: Channel) {
  if (!await confirm({ title: `Remove ${channel.Name}?`, description: 'No alerts are sent to this channel anymore.', action: 'Remove channel' })) return
  if (await run(() => api.post('/api/alert/channel/remove', { id: channel.ID }), 'Channel removed')) reload()
}
</script>

<template>
  <PageHeader title="Alerts" description="Sends a message when something needs your attention. Alerts stop when this server is down, so use a monitor on another machine to notice that.">
    <Button @click="edit()"><PlusIcon data-icon="inline-start" /> Add channel</Button>
  </PageHeader>
  <Columns aside>
    <div class="flex flex-col gap-5">
      <Notice v-if="error" kind="error">{{ error }}</Notice>
      <Skeleton v-else-if="!data" class="h-48" />
      <Notice v-else-if="!data.Channels?.length" title="No channel">Add one to receive alerts.</Notice>
      <template v-else>
        <SectionCard v-for="row in data.Channels" :key="row.ID" :title="row.Name">
          <template #action><Badge :variant="row.Enabled ? 'success' : 'secondary'">{{ row.Enabled ? 'On' : 'Off' }}</Badge></template>
          <div class="flex items-center gap-3.5">
            <IconTile :icon="row.Type === 'telegram' ? SendIcon : WebhookIcon" :tone="row.Type === 'telegram' ? 'info' : 'violet'" />
            <div class="min-w-0">
              <p class="font-medium">{{ row.Type === 'telegram' ? 'Telegram' : 'Webhook' }}</p>
              <p v-if="data.Deliveries?.[row.ID]" class="text-[0.8125rem] wrap-anywhere">
                <span class="text-muted-foreground">Last delivery {{ new Date(data.Deliveries[row.ID]!.Time).toLocaleString() }}, </span>
                <span :class="data.Deliveries[row.ID]!.Error ? 'text-destructive' : 'text-success'">{{ data.Deliveries[row.ID]!.Error ? `failed: ${data.Deliveries[row.ID]!.Error}` : 'sent' }}</span>
              </p>
              <p v-else class="text-muted-foreground text-[0.8125rem]">No delivery yet</p>
            </div>
          </div>
          <ul class="flex flex-wrap gap-1.5" aria-label="Alerts"><li v-for="event in row.Events" :key="event"><Badge variant="secondary">{{ events[event]?.[0] ?? event }}</Badge></li></ul>
          <template #footer>
            <ActionButton variant="outline" size="sm" :action="() => test(row)"><template #icon><SendIcon data-icon="inline-start" /></template>Test</ActionButton>
            <div class="ml-auto flex gap-1.5">
              <IconButton :icon="PencilIcon" variant="info" :label="`Edit ${row.Name}`" @click="edit(row)" />
              <IconButton :icon="Trash2Icon" :label="`Remove ${row.Name}`" variant="destructive-soft" @click="remove(row)" />
            </div>
          </template>
        </SectionCard>
      </template>
    </div>

    <SectionCard title="Settings">
      <SwitchField :model-value="!!settings.Enabled" label="Enable alerts" description="Turns all channels on or off" @update:model-value="on => settings.Enabled = !!on" />
      <div class="grid gap-5 @sm:grid-cols-2">
        <TextField :model-value="Number(settings.UpstreamFailures)" type="number" min="1" max="20" label="Failed checks before an upstream is down" @update:model-value="value => settings.UpstreamFailures = value ?? ''" />
        <TextField :model-value="Number(settings.CooldownMinutes)" type="number" min="1" max="1440" label="Pause before an alert is repeated (minutes)" @update:model-value="value => settings.CooldownMinutes = value ?? ''" />
        <TextField :model-value="Number(settings.LoginFailures)" type="number" min="1" max="100" label="Failed logins before an alert" @update:model-value="value => settings.LoginFailures = value ?? ''" />
        <TextField :model-value="Number(settings.LoginWindowMinutes)" type="number" min="1" max="1440" label="Time window for failed logins (minutes)" @update:model-value="value => settings.LoginWindowMinutes = value ?? ''" />
      </div>
      <template #footer><ActionButton :disabled="!data" :action="saveSettings">Save</ActionButton></template>
    </SectionCard>
  </Columns>

  <FormDialog v-model:open="open" :title="editing ? 'Edit channel' : 'Add channel'" :submit="submit">
    <TextField v-model="form.Name" label="Name" required maxlength="64" placeholder="Operations team" />
    <SelectField v-model="form.Type" label="Type" :options="[{ value: 'telegram', label: 'Telegram' }, { value: 'webhook', label: 'Webhook' }]" />
    <template v-if="form.Type === 'telegram'">
      <TextField v-model="form.TelegramBotToken" label="Bot token" type="password" autocomplete="new-password" :placeholder="editing?.Type === 'telegram' ? 'Saved, enter a new one to replace it' : ''" description="Create a bot with @BotFather, then send it a message" />
      <TextField v-model="form.TelegramChatID" label="Chat ID" placeholder="123456789" description="A number, or the @name of a channel" />
    </template>
    <TextField v-else v-model="form.WebhookURL" label="Webhook URL" placeholder="https://example.com/hook" spellcheck="false" description="Receives a POST request with JSON. Works with Slack-compatible webhooks." />
    <h3 class="text-sm font-medium">Send these alerts</h3>
    <SwitchField v-for="([label, description], event) in events" :key="event" :label="label" :description="description" :model-value="form.Events.includes(event)" @update:model-value="on => form.Events = on ? [...form.Events, event] : form.Events.filter(e => e !== event)" />
    <SwitchField v-model="form.Enabled" label="Enable this channel" />
  </FormDialog>
</template>
