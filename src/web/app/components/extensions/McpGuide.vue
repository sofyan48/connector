<script setup lang="ts">
import { CopyIcon } from '@lucide/vue'
import { computed, ref } from 'vue'
import IconButton from '@/components/common/IconButton.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { copyText } from '@/lib/action'
import type { McpState } from '@/lib/mcpSetup'
import { domainOf } from '@/lib/mcpSetup'

/** What to do in Claude once MCP is on */
const props = defineProps<{ state: McpState }>()

const oauth = computed(() => props.state.Settings.OAuth.Enabled)
const publicAddress = computed(() => {
  const { Path, Settings } = props.state
  const domain = domainOf(props.state)
  // With OAuth, clients only accept the address in the settings
  return oauth.value ? Settings.OAuth.PublicURL + Path : domain && `https://${domain}${Path}`
})
const chosen = ref<'web' | 'code'>('web')
const client = computed({ get: () => publicAddress.value ? chosen.value : 'code', set: value => chosen.value = value })

const local = computed(() => `http://127.0.0.1:${props.state.Settings.Port}${props.state.Path}`)
const command = computed(() => `claude mcp add --transport http connector ${publicAddress.value || local.value}`)
const tokenCommand = computed(() => `${command.value} --header "Authorization: Bearer <token>"`)

interface Step { text: string, link?: { label: string, url: string }, copy?: string }
const steps = computed<Step[]>(() => {
  if (client.value === 'web') {
    return [
      { text: 'Open', link: { label: 'Connectors in Claude', url: 'https://claude.ai/customize/connectors' } },
      { text: 'Select Add > Add custom connector and enter this address', copy: publicAddress.value },
      ...oauth.value
        ? [{ text: 'Select OAuth, leave the client ID empty and connect' }, { text: 'Sign in with your username and password. The admin account does not work here.' }]
        : [{ text: 'Select API key, sent as Authorization: Bearer, and enter an access token' }],
    ]
  }
  if (oauth.value) return [{ text: 'Run this command', copy: command.value }, { text: 'Start claude, enter /mcp and select Authenticate' }]
  return [{ text: 'Run this command with an access token', copy: tokenCommand.value }]
})
/** With a login page, both ways to sign in work */
const alternative = computed<Step | undefined>(() => {
  if (!oauth.value) return
  return client.value === 'web'
    ? { text: 'Or select API key instead of OAuth, sent as Authorization: Bearer, and enter an access token' }
    : { text: 'Or run this command with an access token', copy: tokenCommand.value }
})
</script>

<template>
  <SectionCard title="Add it to Claude">
    <Tabs v-if="publicAddress" v-model="client">
      <TabsList aria-label="Client">
        <TabsTrigger value="web">Claude on the web</TabsTrigger>
        <TabsTrigger value="code">Claude Code</TabsTrigger>
      </TabsList>
    </Tabs>
    <ol class="flex flex-col gap-3.5">
      <li v-for="(step, index) in steps" :key="step.text" class="flex gap-3">
        <span class="bg-secondary grid size-6 shrink-0 place-items-center rounded-full text-xs font-semibold" aria-hidden="true">{{ index + 1 }}</span>
        <div class="flex min-w-0 flex-1 flex-col gap-2 pt-0.5">
          <p>{{ step.text }} <a v-if="step.link" class="underline" :href="step.link.url" target="_blank" rel="noopener noreferrer">{{ step.link.label }}</a></p>
          <div v-if="step.copy" class="bg-field flex items-center gap-2 rounded-lg border py-1 pr-1 pl-3.5">
            <code class="min-w-0 flex-1 break-all">{{ step.copy }}</code>
            <IconButton :icon="CopyIcon" label="Copy" @click="copyText(step.copy)" />
          </div>
        </div>
      </li>
    </ol>
    <div v-if="alternative" class="text-muted-foreground flex flex-col gap-2 pl-9">
      <p>{{ alternative.text }}</p>
      <div v-if="alternative.copy" class="bg-field flex items-center gap-2 rounded-lg border py-1 pr-1 pl-3.5">
        <code class="min-w-0 flex-1 break-all">{{ alternative.copy }}</code>
        <IconButton :icon="CopyIcon" label="Copy" @click="copyText(alternative.copy)" />
      </div>
    </div>
  </SectionCard>
</template>
