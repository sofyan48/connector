<script setup lang="ts">
import { GlobeIcon } from '@lucide/vue'
import { useEventListener } from '@vueuse/core'
import { ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import { api } from '@/lib/api'
import type { NavItem } from '@/lib/navigation'
import { mainPages, navigation } from '@/lib/navigation'
import { hostPath } from '@/lib/proxy'

const open = defineModel<boolean>('open', { required: true })
const router = useRouter()
const hosts = ref<string[]>([])

useEventListener('keydown', (event) => {
  if (event.key.toLowerCase() === 'k' && (event.metaKey || event.ctrlKey)) {
    event.preventDefault()
    open.value = !open.value
  }
})

watch(open, async (isOpen) => {
  if (!isOpen) return
  // The pages can still be searched when the hosts fail to load
  const list = await api.post<{ RootOrMatchingDomain: string }[] | null>('/api/proxy/list', { type: 'host' }).catch(() => null)
  hosts.value = (list ?? []).map(host => host.RootOrMatchingDomain)
})

function go(item: NavItem) {
  open.value = false
  router.push(item.to)
}
</script>

<template>
  <CommandDialog v-model:open="open" title="Search" description="Search for a page or proxy host">
    <CommandInput placeholder="Search pages and hosts..." />
    <CommandList>
      <CommandEmpty>Nothing found.</CommandEmpty>
      <CommandGroup v-if="hosts.length" heading="Hosts">
        <CommandItem v-for="host in hosts" :key="host" :value="`host:${host}`" @select="go({ title: host, icon: GlobeIcon, to: hostPath(host) })">
          <GlobeIcon />
          {{ host }}
        </CommandItem>
      </CommandGroup>
      <CommandGroup v-for="(group, index) in [{ title: undefined, items: mainPages }, ...navigation]" :key="index" :heading="group.title">
        <CommandItem v-for="item in group.items" :key="item.title" :value="`page:${item.title}`" @select="go(item)">
          <component :is="item.icon" />
          {{ item.title }}
        </CommandItem>
      </CommandGroup>
    </CommandList>
  </CommandDialog>
</template>
