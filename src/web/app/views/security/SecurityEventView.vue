<script setup lang="ts">
import type { EventAnalysis, EventSample, SecurityEvent } from '@/lib/securityEvents'
import { ArrowLeftIcon, BanIcon, GlobeIcon, ServerIcon, SparklesIcon, UserIcon } from '@lucide/vue'
import { computed, ref, useTemplateRef, watch } from 'vue'
import Columns from '@/components/common/Columns.vue'
import FlowStrip from '@/components/common/FlowStrip.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import AiAnalysis from '@/components/security/AiAnalysis.vue'
import type { BanRequest } from '@/components/security/BanDialog.vue'
import BanDialog from '@/components/security/BanDialog.vue'
import EventRequest from '@/components/security/EventRequest.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Spinner } from '@/components/ui/spinner'
import { useResource } from '@/composables/useResource'
import { api } from '@/lib/api'
import { explainPayload } from '@/lib/payload'
import { countryName, formatBytes, formatDuration } from '@/lib/format'
import { actions, assess, explain, severities, severityVariant, types } from '@/lib/securityEvents'

/** What is needed to analyze a security event: the requests, how they were answered and what else the client did */
const props = defineProps<{ id: string }>()
const { data, error, reload } = useResource(() => api.get<{ Event: SecurityEvent, Hostname: string, Banned: boolean, BanProblem: string, AIEnabled: boolean, Analysis: EventAnalysis | null, Analyzing: boolean }>('/api/securityevents/get', { id: props.id }))
const index = ref(0)
watch(() => props.id, () => {
  index.value = 0
  reload()
})

const ai = useTemplateRef('ai')
const aiLabel = computed(() => {
  if (ai.value?.busy) return 'Analyzing'
  if (data.value?.Analysis) return 'Show analysis'
  return data.value?.AIEnabled ? 'Analyze with AI' : 'Set up AI'
})
const banning = ref<BanRequest>()
const time = (value: string) => new Date(value).toLocaleString()
const event = computed(() => data.value?.Event)
const samples = computed(() => event.value?.Samples ?? [])
const sample = computed<EventSample | undefined>(() => samples.value[index.value])
const explanation = computed(() => event.value && explain(event.value))
const assessment = computed(() => event.value && assess(event.value, sample.value))
const isLeak = computed(() => event.value?.Type === 'dataleak')
const ruleIDs = computed(() => [...new Set(samples.value.flatMap(item => (item.Findings ?? []).map(finding => finding.Rule)))])

/** Several rules often match the same value, so that is only shown once */
const findings = computed(() => {
  const groups: { location: string, match?: string, hidden?: boolean, rules: { id: string, message: string }[] }[] = []
  for (const { Rule, Message, Location, Match, Hidden } of sample.value?.Findings ?? []) {
    let group = groups.find(item => item.location === Location && item.match === Match)
    if (!group) groups.push(group = { location: Location, match: Match, hidden: Hidden, rules: [] })
    group.rules.push({ id: Rule, message: Message })
  }
  return groups
})
/** What the attack does, from the matched values or else from the whole request */
const payloads = computed(() => {
  if (!event.value || isLeak.value) return []
  const isCommand = ['Remote command execution', 'Code injection or SSRF'].includes(event.value.Rule)
  const request = sample.value?.Request
  let target = `${sample.value?.Path ?? event.value.Path}${request?.Query ? `?${request.Query.replaceAll('+', ' ')}` : ''}`
  try {
    target = decodeURIComponent(target)
  }
  catch {
    // Not encoded correctly, or cut off
  }
  const texts = findings.value.length ? findings.value.flatMap(finding => finding.match ?? []) : [target, request?.Body ?? '']
  return texts.map(text => explainPayload(text, isCommand && findings.value.length > 0))
})
const steps = computed(() => payloads.value.flatMap(payload => payload.parts).filter((part, position, all) => all.findIndex(other => other.text === part.text) === position))
const decoded = computed(() => payloads.value.flatMap(payload => payload.decoded ?? []))
/** The rules for commands also match paths of system files */
const noCommand = computed(() => event.value?.Rule === 'Remote command execution' && findings.value.some(finding => finding.match) && !payloads.value.some(payload => payload.hasCommand))
const marks = computed(() => isLeak.value ? [] : findings.value.flatMap(finding => finding.match ?? []))

const answer = computed(() => sample.value?.Response)
const nodes = computed(() => {
  if (!event.value) return []
  const { IP, Country, Host, Path, Action } = event.value
  return [
    { icon: UserIcon, title: IP, note: Country ? countryName(Country) : 'Unknown country' },
    { icon: GlobeIcon, title: Host, note: sample.value?.Path ?? Path },
    answer.value?.Upstream
      ? { icon: ServerIcon, title: answer.value.Upstream, note: `Upstream, answered ${answer.value.StatusCode}`, active: true }
      : { icon: ServerIcon, title: 'Upstream', note: Action === 'blocked' ? 'Not reached' : 'Not recorded' },
  ]
})
/** How long the detections went on, e.g. to tell an attack from a single request */
const period = computed(() => {
  if (!event.value) return ''
  const seconds = (Date.parse(event.value.LastSeen) - Date.parse(event.value.FirstSeen)) / 1000
  const count = event.value.Count.toLocaleString()
  if (seconds < 1) return count
  return `${count} in ${seconds < 60 ? `${Math.ceil(seconds)}s` : formatDuration(seconds)}`
})
const response = computed(() => answer.value
  ? [
      ['Upstream', answer.value.Upstream || '-'],
      ['Status', String(answer.value.StatusCode)],
      ['Time', answer.value.Duration ? `${answer.value.Duration} ms` : 'Less than 1 ms'],
      ['Size', answer.value.Size >= 0 ? formatBytes(answer.value.Size) : 'Not known in advance'],
      ['Type', answer.value.ContentType || '-'],
      ...(answer.value.Headers ?? []).map(header => [header.Name, header.Value]),
    ]
  : [])
const client = computed(() => event.value
  ? [
      ['Address', event.value.IP],
      ['Country', event.value.Country ? countryName(event.value.Country) : 'Unknown'],
      ...(data.value?.Hostname ? [['Hostname', data.value.Hostname]] : []),
      ...(sample.value?.Request?.Connected ? [['Connected through', sample.value.Request.Connected]] : []),
      ['Program', sample.value?.UserAgent || event.value.UserAgent || '(no User-Agent)'],
      ...(sample.value?.Request?.Protocol ? [['Connection', [sample.value.Request.Protocol, sample.value.Request.TLS || 'not encrypted'].join(', ')]] : []),
    ]
  : [])
const facts = computed(() => [{ title: 'Response', rows: response.value }, { title: 'Client', rows: client.value }].filter(card => card.rows.length))
const attack = computed(() => event.value
  ? [
      ['First seen', time(event.value.FirstSeen)],
      ['Last seen', time(event.value.LastSeen)],
      ['Requests', period.value],
      ...(explanation.value?.cwe ? [['Weakness', `CWE-${explanation.value.cwe}`]] : []),
      ...(event.value.Type === 'threat' ? [['Aimed at', answer.value?.Upstream || event.value.Host]] : []),
      ['Stopped', event.value.Action === 'blocked' ? 'Yes, blocked' : event.value.Action === 'banned' ? 'Client banned' : 'No, preview only'],
    ]
  : [])
const advice = computed(() => [
  ['What to check', explanation.value?.check],
  ['Is it a false positive?', ruleIDs.value.length ? `If normal use of the site causes this, exclude ${ruleIDs.value.join(', ')} in the threat detection of this host.` : undefined],
].filter(([, text]) => text))
</script>

<template>
  <BanDialog v-model="banning" @banned="reload" />
  <Button variant="ghost" size="sm" as-child class="-mb-3 -ml-2.5 self-start">
    <RouterLink to="/security-events"><ArrowLeftIcon data-icon="inline-start" /> Security Events</RouterLink>
  </Button>
  <PageHeader :title="event?.Rule ?? 'Security event'" :description="explanation?.meaning">
    <template v-if="event" #badge>
      <StatusBadge :variant="severityVariant(event.Severity)">{{ severities[event.Severity] ?? event.Severity }}</StatusBadge>
      <Badge variant="secondary">{{ types[event.Type] ?? event.Type }}</Badge>
      <Badge variant="secondary">{{ actions[event.Action] ?? event.Action }}</Badge>
    </template>
    <Button v-if="event" variant="outline" @click="ai?.show()"><Spinner v-if="ai?.busy" data-icon="inline-start" /><SparklesIcon v-else data-icon="inline-start" /> {{ aiLabel }}</Button>
    <Button v-if="event" variant="destructive" :disabled="data?.Banned || !!data?.BanProblem" @click="banning = { ip: event.IP, reason: `${event.Rule} on ${event.Host}` }"><BanIcon data-icon="inline-start" /> {{ data?.Banned ? 'Banned' : `Ban ${event.IP}` }}</Button>
  </PageHeader>

  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Skeleton v-else-if="!event" class="h-64" />
  <template v-else>
    <Notice v-if="data?.BanProblem">This client cannot be banned: {{ data.BanProblem }}.</Notice>
    <FlowStrip :nodes="nodes" />
    <!-- The main cards stretch to the height of the ones next to them -->
    <Columns aside>
      <SectionCard title="What matched" class="[&>[data-slot=card-content]]:flex-1">
        <div v-if="!findings.length" class="flex flex-col gap-2">
          <h3 class="text-base font-semibold">{{ event.Type === 'threat' || isLeak ? event.Detail : event.Rule }}</h3>
          <p v-if="event.Type !== 'threat' && !isLeak && (sample?.Detail || event.Detail)">{{ sample?.Detail || event.Detail }}</p>
          <p v-if="!sample" class="bg-muted text-muted-foreground rounded-xl px-4 py-3.5">The attack itself was not recorded, as this event is from an older version of Connector. New events show the commands and values that were sent.</p>
        </div>
        <div v-for="(finding, position) in findings" :key="position" class="flex flex-col gap-3" :class="{ 'border-t pt-5': position }">
          <div class="flex flex-col gap-2">
            <h3 class="text-base font-semibold break-all">{{ finding.location }}</h3>
            <code v-if="finding.match" class="bg-destructive-soft text-destructive rounded-xl px-4 py-3.5 font-mono text-base wrap-anywhere whitespace-pre-wrap">{{ finding.match }}</code>
            <p v-else-if="finding.hidden" class="bg-muted text-muted-foreground rounded-xl px-4 py-3.5">Value hidden, this field is likely to contain a secret</p>
          </div>
          <ul class="flex flex-col gap-2">
            <li v-for="rule in finding.rules" :key="rule.id" class="flex items-baseline gap-3">
              <Badge variant="secondary" class="font-mono">{{ rule.id }}</Badge>
              <span class="min-w-0">{{ rule.message }}</span>
            </li>
          </ul>
        </div>
        <div v-if="steps.length || noCommand" class="flex flex-col gap-3 border-t pt-5">
          <h3 class="text-base font-semibold">What it tries to do</h3>
          <p v-if="noCommand">No known command was found in this value. The rules also match paths of system files and characters of a shell, so this may be an attempt to read a file or a false positive.</p>
          <dl class="flex flex-col gap-2.5">
            <div v-for="part in steps" :key="part.text" class="grid gap-x-4 gap-y-1 @lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
              <dt><code class="bg-muted rounded-md px-1.5 py-0.5 font-mono text-[0.8125rem] wrap-anywhere">{{ part.text }}</code></dt>
              <dd>{{ part.meaning }}</dd>
            </div>
          </dl>
          <div v-for="script in decoded" :key="script" class="flex flex-col gap-2">
            <h3 class="font-semibold">Decoded script</h3>
            <code class="bg-destructive-soft text-destructive rounded-xl px-4 py-3.5 font-mono wrap-anywhere whitespace-pre-wrap">{{ script }}</code>
          </div>
        </div>
        <div v-if="explanation?.impact" class="flex flex-col gap-1">
          <h3 class="font-semibold">{{ isLeak ? 'Why it matters' : 'If the attack works' }}</h3>
          <p>{{ explanation.impact }}</p>
        </div>
        <dl class="mt-auto grid gap-x-5 gap-y-4 border-t pt-5 @lg:grid-cols-3">
          <div v-for="[name, value] in attack" :key="name" class="flex min-w-0 flex-col gap-0.5">
            <dt class="text-muted-foreground">{{ name }}</dt>
            <dd class="font-medium wrap-anywhere">
              <a v-if="name === 'Weakness'" :href="`https://cwe.mitre.org/data/definitions/${explanation?.cwe}.html`" target="_blank" rel="noopener" class="text-primary hover:underline">{{ value }}</a>
              <template v-else>{{ value }}</template>
            </dd>
          </div>
        </dl>
      </SectionCard>
      <SectionCard title="Assessment">
        <div v-if="assessment" class="flex flex-col items-start gap-2">
          <StatusBadge :variant="assessment.level">{{ assessment.title }}</StatusBadge>
          <p>{{ assessment.text }}</p>
        </div>
        <div v-for="[title, text] in advice" :key="title" class="flex flex-col gap-1">
          <h3 class="font-semibold">{{ title }}</h3>
          <p>{{ text }}</p>
        </div>
      </SectionCard>
    </Columns>
    <AiAnalysis ref="ai" :id="id" :key="id" :enabled="!!data?.AIEnabled" :running="!!data?.Analyzing" :analysis="data?.Analysis" :count="event.Count" :reload="reload" />
    <Columns aside>
      <SectionCard title="Request" class="[&>[data-slot=card-content]]:flex-1" :description="sample && time(sample.Time)">
        <template v-if="samples.length > 1" #action>
          <div class="flex flex-wrap justify-end gap-1.5" role="group" aria-label="Latest requests">
            <Button v-for="(_, position) in samples" :key="position" size="xs" :variant="position === index ? 'default' : 'outline'" :aria-pressed="position === index" @click="index = position">{{ position ? `Earlier ${position}` : 'Latest' }}</Button>
          </div>
        </template>
        <p v-if="!sample" class="text-muted-foreground">This event was recorded by an older version, which did not keep the request.</p>
        <EventRequest v-else class="flex-1" :sample="sample" :host="event.Host" :marks="marks" />
      </SectionCard>
      <div class="flex flex-col gap-5">
        <SectionCard v-for="{ title, rows } in facts" :key="title" :title="title" class="last:flex-1">
          <dl class="grid grid-cols-[auto_minmax(0,1fr)] gap-x-5 gap-y-2.5">
            <template v-for="[name, value] in rows" :key="name">
              <dt class="text-muted-foreground">{{ name }}</dt>
              <dd class="text-right font-medium wrap-anywhere">{{ value }}</dd>
            </template>
          </dl>
        </SectionCard>
      </div>
    </Columns>
  </template>
</template>
