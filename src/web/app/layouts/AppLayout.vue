<script setup lang="ts">
import { PanelLeftCloseIcon, PanelLeftOpenIcon, SearchIcon, UserIcon } from '@lucide/vue'
import { useEventListener } from '@vueuse/core'
import { ref } from 'vue'
import AppLogo from '@/components/AppLogo.vue'
import AppMenu from '@/components/AppMenu.vue'
import AppMenuIcons from '@/components/AppMenuIcons.vue'
import CommandPalette from '@/components/CommandPalette.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import LogoutButton from '@/components/LogoutButton.vue'
import MobileMenu from '@/components/MobileMenu.vue'
import ThemeMenu from '@/components/ThemeMenu.vue'
import { Button } from '@/components/ui/button'
import { TooltipProvider } from '@/components/ui/tooltip'
import { useRefresh } from '@/composables/useRefresh'
import { SOURCE_URL } from '@/lib/source'
import { useLayoutStore } from '@/stores/layout'
import { usePluginsStore } from '@/stores/plugins'
import { useSessionStore } from '@/stores/session'
import { useSystemStore } from '@/stores/system'

const session = useSessionStore()
const system = useSystemStore()
useRefresh(system.load, 3_600_000)
// Enabled plugins have a page in the menu
useRefresh(usePluginsStore().load, 60_000)
const searchOpen = ref(false)
const isMac = /Mac|iPhone|iPad/.test(navigator.userAgent)
const searchKey = isMac ? '⌘K' : 'Ctrl K'
const sidebarKey = isMac ? '⌘B' : 'Ctrl B'

// Leaves only the icons of the menu. Narrow screens have the menu in a sheet instead.
const layout = useLayoutStore()
useEventListener('keydown', (e: KeyboardEvent) => {
  if (e.key.toLowerCase() !== 'b' || !(isMac ? e.metaKey : e.ctrlKey) || e.shiftKey || e.altKey) return
  if (!window.matchMedia('(min-width: 48rem)').matches) return
  e.preventDefault()
  layout.collapsed = !layout.collapsed
})
</script>

<template>
  <TooltipProvider :delay-duration="0">
    <div class="flex min-h-svh">
      <aside class="ink sticky top-0 flex h-svh shrink-0 flex-col max-md:hidden" :class="layout.collapsed ? 'w-17' : 'w-64'">
        <div class="flex flex-col gap-3 px-3 pt-4 pb-3" :class="{ 'items-center': layout.collapsed }">
          <div class="flex items-center justify-between gap-2" :class="{ 'flex-col': layout.collapsed }">
            <RouterLink to="/" aria-label="Connector" class="focus-visible:ring-ring flex items-center gap-3 rounded-lg py-1 text-lg font-semibold tracking-tight outline-none focus-visible:ring-2" :class="{ 'px-2': !layout.collapsed }">
              <AppLogo class="size-8" /> <span v-if="!layout.collapsed">Connector</span>
            </RouterLink>
            <Button
              variant="ghost" size="icon" class="text-muted-foreground"
              :aria-label="layout.collapsed ? 'Expand sidebar' : 'Collapse sidebar'" :aria-expanded="!layout.collapsed"
              :title="`${layout.collapsed ? 'Expand' : 'Collapse'} sidebar (${sidebarKey})`" @click="layout.collapsed = !layout.collapsed"
            >
              <component :is="layout.collapsed ? PanelLeftOpenIcon : PanelLeftCloseIcon" class="size-4.75" />
            </Button>
          </div>
          <Button v-if="layout.collapsed" variant="outline" size="icon" class="text-muted-foreground" aria-label="Search pages and hosts" :title="`Search (${searchKey})`" @click="searchOpen = true"><SearchIcon class="size-4.75" /></Button>
          <Button v-else variant="outline" class="text-muted-foreground justify-start font-normal" @click="searchOpen = true">
            <SearchIcon data-icon="inline-start" /> Search
            <kbd class="ml-auto font-mono text-xs">{{ searchKey }}</kbd>
          </Button>
        </div>
        <AppMenuIcons v-if="layout.collapsed" class="min-h-0 flex-1 overflow-y-auto px-3 pb-4 [scrollbar-width:none]" />
        <AppMenu v-else class="min-h-0 flex-1 overflow-y-auto px-3 pb-4 [scrollbar-width:thin]" />
        <div class="flex items-center gap-1 border-t px-3 py-2.5" :class="{ 'flex-col': layout.collapsed }">
          <div v-if="session.authEnabled && !layout.collapsed" class="flex min-w-0 items-center gap-2.5 pl-2 text-sm">
            <UserIcon class="text-muted-foreground size-4.75 shrink-0" /> <span class="truncate">{{ session.username }}</span>
          </div>
          <div class="flex gap-1" :class="layout.collapsed ? 'flex-col' : 'ml-auto'"><ThemeMenu /><LogoutButton /></div>
        </div>
      </aside>
      <div class="flex min-w-0 flex-1 flex-col">
        <header class="ink sticky top-0 z-20 flex items-center gap-1 px-3 py-2 md:hidden">
          <MobileMenu />
          <RouterLink to="/" class="mr-auto flex items-center gap-2.5 pl-1 text-lg font-semibold tracking-tight"><AppLogo class="size-7" /> Connector</RouterLink>
          <Button variant="ghost" size="icon" class="text-muted-foreground" aria-label="Search pages and hosts" @click="searchOpen = true"><SearchIcon class="size-4.75" /></Button>
          <ThemeMenu />
          <LogoutButton />
        </header>
        <main class="bg-background flex flex-1 flex-col px-4 pt-6 pb-8 md:px-[clamp(1.25rem,2.6vw,2.25rem)] md:pt-8">
          <div class="mx-auto flex w-full max-w-[82.5rem] flex-1 flex-col gap-6">
            <RouterView />
          </div>
          <footer class="text-muted-foreground mx-auto mt-10 w-full max-w-[82.5rem] text-xs">
            Connector {{ system.info?.Version }} ·
            <a href="https://www.gnu.org/licenses/agpl-3.0.html" target="_blank" rel="noopener" class="hover:underline">AGPL</a> ·
            <a :href="SOURCE_URL" target="_blank" rel="noopener" class="hover:underline">Source code</a>
          </footer>
        </main>
      </div>
    </div>
    <CommandPalette v-model:open="searchOpen" />
    <ConfirmDialog />
  </TooltipProvider>
</template>
