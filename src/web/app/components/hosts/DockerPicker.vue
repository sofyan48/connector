<script setup lang="ts">
import { useStorage } from '@vueuse/core'
import { computed, ref, watch } from 'vue'
import Notice from '@/components/common/Notice.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Item, ItemActions, ItemContent, ItemDescription, ItemGroup, ItemTitle } from '@/components/ui/item'
import { api, errorMessage } from '@/lib/api'
import { useHostsStore } from '@/stores/hosts'

interface Container {
  Id: string
  Names: string[]
  State: string
  Labels: Record<string, string> | null
  Ports: { PublicPort?: number, PrivatePort: number }[] | null
  HostConfig: { NetworkMode: string }
  NetworkSettings: { Networks: Record<string, { NetworkID: string, IPAddress: string }> }
}
interface Entry { key: string, name: string, detail: string, target?: string }

const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ pick: [name: string, target: string] }>()

const runningOnly = useStorage('showOnlyRunning', false)
const unexposed = useStorage('showUnexposed', false)
const search = ref('')
const error = ref('')
const containers = ref<Container[]>()
const hosts = useHostsStore()
const usedTargets = computed(() => new Set(hosts.all?.flatMap(host => (host.ActiveOrigins ?? []).map(origin => origin.OriginIpOrDomain))))

watch(open, async (isOpen) => {
  if (!isOpen) return
  error.value = ''
  try {
    const [docker] = await Promise.all([api.get<{ containers: Container[] | null }>('/api/docker/containers'), hosts.loadHosts()])
    if (hosts.error) throw new Error(hosts.error)
    containers.value = docker.containers ?? []
  }
  catch (e) {
    error.value = errorMessage(e)
  }
})

const groups = computed(() => {
  const all = containers.value ?? []
  const connector = all.find(c => c.Labels?.['io.github.sofyan48.connector.container-identifier'] === 'Connector')
  const connectorNetworks = Object.values(connector?.NetworkSettings.Networks ?? {}).map(network => network.NetworkID)
  const shared: Entry[] = []
  const hostMode: Entry[] = []
  const others: Entry[] = []
  const existing: Entry[] = []

  for (const container of all) {
    const mode = container.HostConfig.NetworkMode
    if (mode === 'none' || (runningOnly.value && container.State !== 'running')) continue
    const name = container.Names[0]!.replace(/^\//, '')
    if (mode === 'host') {
      hostMode.push({ key: container.Id, name, detail: 'host.docker.internal, enter the port yourself', target: 'host.docker.internal:' })
      continue
    }
    const networks = Object.values(container.NetworkSettings.Networks)
    const ports = container.Ports ?? []
    if (!networks.some(network => connectorNetworks.includes(network.NetworkID))) {
      const ips = networks.map(network => network.IPAddress).filter(Boolean)
      const numbers = [...new Set(ports.map(port => port.PublicPort || port.PrivatePort))]
      others.push({ key: container.Id, name, detail: ips.length && numbers.length ? `IPs: ${ips.join(', ')}. Ports: ${numbers.join(', ')}` : 'No IPs or ports' })
      continue
    }
    for (const port of ports) {
      const target = `${name}:${port.PublicPort || port.PrivatePort}`
      if ([...shared, ...existing].some(entry => entry.key === target)) continue
      if (usedTargets.value.has(target)) existing.push({ key: target, name, detail: target })
      else if (port.PublicPort || unexposed.value) shared.push({ key: target, name, detail: target, target })
    }
  }

  const text = search.value.trim().toLowerCase()
  return [
    { title: 'On the networks of Connector', description: 'The networks must support Docker name resolution.', entries: shared },
    { title: 'Using the host network', description: 'Enter the port after adding one.', entries: hostMode },
    { title: 'On other networks', description: 'Not connected to the networks of Connector. Configure these by hand.', entries: others },
    { title: 'Already used by a host', description: '', entries: existing },
  ].map(group => ({
    ...group,
    entries: group.entries.filter(entry => `${entry.name} ${entry.detail}`.toLowerCase().includes(text)).sort((a, b) => a.key.localeCompare(b.key)),
  })).filter(group => group.entries.length)
})

function pick(entry: Entry) {
  emit('pick', entry.name, entry.target!)
  open.value = false
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
      <DialogHeader>
        <DialogTitle>Pick a Docker container</DialogTitle>
        <DialogDescription>Fills in the name and the target address.</DialogDescription>
      </DialogHeader>
      <SearchInput v-model="search" placeholder="Search containers" />
      <SwitchField v-model="runningOnly" label="Only running containers" />
      <SwitchField v-model="unexposed" label="Include ports that are not exposed" />
      <Notice v-if="error" kind="error">{{ error }}</Notice>
      <p v-else-if="!groups.length" class="text-muted-foreground py-6 text-center text-sm">
        {{ containers ? 'No container found' : 'Loading containers...' }}
      </p>
      <section v-for="group in groups" :key="group.title" class="flex flex-col gap-2">
        <h3 class="font-medium">{{ group.title }}</h3>
        <p v-if="group.description" class="text-muted-foreground text-xs">{{ group.description }}</p>
        <ItemGroup class="gap-2">
          <Item v-for="entry in group.entries" :key="entry.key" variant="outline" size="sm">
            <ItemContent>
              <ItemTitle>{{ entry.name }}</ItemTitle>
              <ItemDescription>{{ entry.detail }}</ItemDescription>
            </ItemContent>
            <ItemActions v-if="entry.target">
              <Button size="sm" variant="outline" @click="pick(entry)">Use</Button>
            </ItemActions>
          </Item>
        </ItemGroup>
      </section>
    </DialogContent>
  </Dialog>
</template>
