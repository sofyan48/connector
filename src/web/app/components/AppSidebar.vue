<script setup lang="ts">
import { ChevronRightIcon } from '@lucide/vue'
import { useStorage } from '@vueuse/core'
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import AppLogo from '@/components/AppLogo.vue'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  useSidebar,
} from '@/components/ui/sidebar'
import { usePlugins } from '@/composables/usePlugins'
import { usePolling } from '@/composables/usePolling'
import { navigation } from '@/lib/navigation'
import { pluginIcon, pluginPath } from '@/lib/plugins'
import { SOURCE_URL } from '@/lib/source'

const route = useRoute()
const { setOpenMobile, state, isMobile } = useSidebar()
const { plugins: installed } = usePlugins()
const { data: info } = usePolling<{ Version: string }>('/api/info/x', 3_600_000)
const plugins = computed(() => (installed.value ?? []).filter(plugin => plugin.Enabled))

// The page itself, or the one that a subpage such as /hosts/example.com belongs to
const activePath = computed(() => navigation.flatMap(group => group.items.map(item => item.to))
  .filter(path => route.path === path || (path !== '/' && route.path.startsWith(`${path}/`)))
  .sort((a, b) => b.length - a.length)[0])

// Groups the user has closed, remembered in this browser
const closedGroups = useStorage<string[]>('connector.sidebar.closedGroups', [])

function isGroupOpen(title?: string) {
  // Without the labels there is no way to open a group, so show all icons
  const iconsOnly = state.value === 'collapsed' && !isMobile.value
  return !title || iconsOnly || !closedGroups.value.includes(title)
}

function setGroupOpen(title: string, open: boolean) {
  closedGroups.value = closedGroups.value.filter(closed => closed !== title)
  if (!open) closedGroups.value.push(title)
}
</script>

<template>
  <Sidebar collapsible="icon">
    <SidebarHeader>
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton size="lg" as-child>
            <RouterLink to="/">
              <AppLogo class="size-8!" />
              <span class="text-lg font-semibold">Connector</span>
            </RouterLink>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarHeader>

    <SidebarContent>
      <nav aria-label="Main">
        <Collapsible
          v-for="(group, index) in navigation"
          :key="index"
          :open="isGroupOpen(group.title)"
          @update:open="open => group.title && setGroupOpen(group.title, open)"
        >
          <SidebarGroup>
            <SidebarGroupLabel v-if="group.title" as-child>
              <CollapsibleTrigger class="group/trigger hover:bg-sidebar-accent w-full">
                {{ group.title }}
                <ChevronRightIcon class="ml-auto transition-transform group-data-[state=open]/trigger:rotate-90" />
              </CollapsibleTrigger>
            </SidebarGroupLabel>
            <CollapsibleContent>
              <SidebarGroupContent>
                <SidebarMenu>
                  <SidebarMenuItem v-for="item in group.items" :key="item.title">
                    <SidebarMenuButton as-child :tooltip="item.title" :is-active="activePath === item.to">
                      <RouterLink :to="item.to" @click="setOpenMobile(false)">
                        <component :is="item.icon" />
                        <span>{{ item.title }}</span>
                      </RouterLink>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                </SidebarMenu>
              </SidebarGroupContent>
            </CollapsibleContent>
          </SidebarGroup>
        </Collapsible>

        <Collapsible
          v-if="plugins.length"
          :open="isGroupOpen('Installed plugins')"
          @update:open="open => setGroupOpen('Installed plugins', open)"
        >
          <SidebarGroup>
            <SidebarGroupLabel as-child>
              <CollapsibleTrigger class="group/trigger hover:bg-sidebar-accent w-full">
                Installed plugins
                <ChevronRightIcon class="ml-auto transition-transform group-data-[state=open]/trigger:rotate-90" />
              </CollapsibleTrigger>
            </SidebarGroupLabel>
            <CollapsibleContent>
              <SidebarGroupContent>
                <SidebarMenu>
                  <SidebarMenuItem v-for="plugin in plugins" :key="plugin.Spec.id">
                    <SidebarMenuButton as-child :tooltip="plugin.Spec.name" :is-active="route.path === pluginPath(plugin.Spec.id)">
                      <RouterLink :to="pluginPath(plugin.Spec.id)" @click="setOpenMobile(false)">
                        <img :src="pluginIcon(plugin.Spec.id)" alt="" class="size-4">
                        <span>{{ plugin.Spec.name }}</span>
                      </RouterLink>
                    </SidebarMenuButton>
                  </SidebarMenuItem>
                </SidebarMenu>
              </SidebarGroupContent>
            </CollapsibleContent>
          </SidebarGroup>
        </Collapsible>
      </nav>
    </SidebarContent>

    <SidebarFooter class="text-muted-foreground text-xs group-data-[collapsible=icon]:hidden">
      <p class="px-2">
        Connector {{ info?.Version }} ·
        <a href="https://www.gnu.org/licenses/agpl-3.0.html" target="_blank" rel="noopener" class="hover:underline">AGPL</a> ·
        <a :href="SOURCE_URL" target="_blank" rel="noopener" class="hover:underline">Source code</a>
      </p>
    </SidebarFooter>
    <SidebarRail />
  </Sidebar>
</template>
