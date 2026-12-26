<script setup lang="ts">
import type { Component } from 'vue'
import { ArrowLeftRightIcon, CornerUpRightIcon, GlobeIcon, HouseIcon, LockIcon, ServerIcon, WaypointsIcon } from '@lucide/vue'
import { computed, ref } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import FlowStrip from '@/components/common/FlowStrip.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StepItem from '@/components/common/StepItem.vue'
import StepList from '@/components/common/StepList.vue'
import { Button } from '@/components/ui/button'
import { useResource } from '@/composables/useResource'
import { api } from '@/lib/api'

interface Step { title: string, text: string, to?: RouteLocationRaw, link?: string, record?: [name: string, type: string, value: string] }
interface Guide { id: string, icon: Component, title: string, text: string, steps: Step[] }

// The setup check of ACME finds the public address
const { data: address } = useResource(() => api.get<string>('/api/acme/wizard', { step: 10 }, 60_000))
const guides = computed<Guide[]>(() => [
  {
    id: 'homepage',
    icon: HouseIcon,
    title: 'Basic homepage',
    text: 'Host a static website and point your domain to it',
    steps: [
      { title: 'Point your domain to Connector', text: 'Add this DNS record at your domain provider. Behind a router, use its public address and forward ports 80 and 443 to this server.', record: ['example.com', 'A', address.value ?? '93.184.215.14'] },
      { title: 'Select what your domain shows', text: 'Select the static web server of Connector, or a reverse proxy target when you already run a server such as Apache or Nginx.', to: '/default-site', link: 'Open Default Site' },
      { title: 'Enable the static web server', text: 'Skip this and the next steps when you use your own web server.', to: '/web-server', link: 'Open Static Web Server' },
      { title: 'Enable WebDAV to upload files', text: 'The WebDAV server only listens on this machine, so the next step makes it reachable.', to: '/web-server', link: 'Open Static Web Server' },
      { title: 'Add a host for WebDAV', text: 'Add a DNS record for a subdomain such as webdav.example.com, then a host with it. Connect with a client such as WinSCP, Cyberduck or your file manager.', to: { path: '/hosts/new', query: { target: '127.0.0.1:5488' } }, link: 'Add host' },
    ],
  },
  {
    id: 'subdomain',
    icon: GlobeIcon,
    title: 'Subdomains',
    text: 'Send each subdomain to its own service',
    steps: [
      { title: 'Point the subdomain to your domain', text: 'Add this DNS record at your domain provider.', record: ['sub.example.com', 'CNAME', 'example.com'] },
      { title: 'Add a host', text: 'Enter the subdomain and the address of the service, such as 192.168.1.100:9096. Turn on TLS if the service only accepts HTTPS, and skip the certificate check if its certificate is self-signed, as with Proxmox or Nextcloud.', to: '/hosts/new', link: 'Add host' },
      { title: 'Check it in the host list', text: 'Open a host there to change its upstreams, security and headers.', to: '/hosts', link: 'Open Hosts' },
    ],
  },
  {
    id: 'tls',
    icon: LockIcon,
    title: 'HTTPS',
    text: 'Use free certificates to serve your sites over HTTPS',
    steps: [
      { title: 'Serve HTTPS', text: 'Set the listening port to 443 and turn on TLS. Also turn on the HTTP server on port 80 and the redirect to HTTPS, so old links keep working.', to: '/ingress', link: 'Open Ingress' },
      { title: 'Request a certificate', text: 'Enter your email address and the domains. Let\'s Encrypt is used unless you select another authority. Port 80 must be reachable, or use a DNS challenge.', to: '/acme', link: 'Open ACME' },
      { title: 'Turn on auto renew', text: 'Free certificates only last a few months. Connector can renew them before they expire.', to: '/acme', link: 'Open ACME' },
      { title: 'Check your certificates', text: 'Connector selects the matching certificate for each host. You can also upload your own ones here.', to: '/certificates', link: 'Open TLS / SSL' },
    ],
  },
  {
    id: 'redirect',
    icon: CornerUpRightIcon,
    title: 'Redirections',
    text: 'Send visitors from one address to another',
    steps: [
      { title: 'Add a redirection', text: 'Enter the old address without http://, such as old.example.com, and the new one with it, such as https://new.example.com.', to: '/redirections', link: 'Open Redirection' },
      { title: 'Keep the path', text: 'Forward the path to send old.example.com/blog to new.example.com/blog. Without it, all visitors arrive at the same page.' },
      { title: 'Select the devices and the status code', text: 'A redirection can be for phones or computers only. Use 307 while you test, and 301 once it is permanent, as browsers remember it.' },
    ],
  },
  {
    id: 'stream',
    icon: ArrowLeftRightIcon,
    title: 'Stream proxy',
    text: 'Forward TCP or UDP, such as for game servers and databases',
    steps: [
      { title: 'Know the difference', text: 'Hosts share ports 80 and 443, as HTTP tells the domain. A stream sends everything on its own port to one server.' },
      { title: 'Add a stream', text: 'For a Minecraft server, listen on :25565 and send it to an address such as 192.168.1.100:25565. Turn on TCP for the Java Edition and UDP for the Bedrock Edition. In Docker, also publish the port.', to: '/streams', link: 'Open Stream Proxy' },
      { title: 'Pass on the client address if needed', text: 'Leave the PROXY protocol off unless your server supports it and needs the address of the client. Version 1 does not work with UDP.' },
    ],
  },
])
const selected = ref('homepage')
const guide = computed(() => guides.value.find(({ id }) => id === selected.value)!)
/** What a guide sets up: what the visitor opens, how Connector receives it and where it goes */
const results: Record<string, [visitor: string, connector: string, target: string, address: string]> = {
  homepage: ['example.com', 'port 80 or 443', 'Static web server', '127.0.0.1:5487'],
  subdomain: ['sub.example.com', 'port 80 or 443', 'Your service', '192.168.1.100:9096'],
  tls: ['https://example.com', 'port 443, TLS', 'Your hosts', 'matched by domain'],
  redirect: ['old.example.com', 'answers with 301 or 307', 'New address', 'https://new.example.com'],
  stream: ['mc.example.com:25565', 'port 25565', 'Your server', '192.168.1.100:25565'],
}
const flow = computed(() => {
  const [visitor, connector, target, address] = results[selected.value]!
  return [
    { icon: GlobeIcon, title: 'Visitor', note: visitor },
    { icon: WaypointsIcon, title: 'Connector', note: connector, active: true },
    { icon: selected.value === 'redirect' ? CornerUpRightIcon : ServerIcon, title: target, note: address },
  ]
})
</script>

<template>
  <PageHeader title="Quick start" description="What do you want to set up?" />
  <div class="grid gap-3.5 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-5" role="group" aria-label="Guides">
    <button v-for="item in guides" :key="item.id" type="button" class="focus-visible:ring-ring flex flex-col gap-3.5 rounded-2xl border p-5 text-left outline-none focus-visible:ring-2 xl:min-h-42" :class="item.id === selected ? 'ink border-transparent' : 'bg-card hover:border-chart-1'" :aria-pressed="item.id === selected" @click="selected = item.id">
      <component :is="item.icon" class="text-primary size-6.5" :stroke-width="1.8" />
      <span class="flex flex-col gap-1">
        <span class="text-base font-semibold">{{ item.title }}</span>
        <span class="text-muted-foreground text-[0.8125rem]">{{ item.text }}</span>
      </span>
    </button>
  </div>
  <SectionCard :title="guide.title" :description="guide.text">
    <StepList :key="guide.id">
      <StepItem v-for="step in guide.steps" :key="step.title" :title="step.title">
        <p class="text-muted-foreground -mt-1.5 max-w-prose text-sm">{{ step.text }}</p>
        <dl v-if="step.record" class="bg-field flex flex-wrap gap-x-8 gap-y-2 rounded-lg border px-4 py-3 text-sm">
          <div v-for="(label, i) in ['Name', 'Type', 'Value']" :key="label"><dt class="text-muted-foreground text-xs">{{ label }}</dt><dd class="font-mono text-[0.8125rem] break-all">{{ step.record[i] }}</dd></div>
        </dl>
        <Button v-if="step.to" variant="outline" size="sm" as-child><RouterLink :to="step.to">{{ step.link }}</RouterLink></Button>
      </StepItem>
    </StepList>
  </SectionCard>
  <FlowStrip label="What you get at the end" :nodes="flow" />
</template>
