<script setup lang="ts">
import { SearchIcon } from '@lucide/vue'
import { ref } from 'vue'
import AccountMenu from '@/components/AccountMenu.vue'
import AppLogo from '@/components/AppLogo.vue'
import AppMenu from '@/components/AppMenu.vue'
import CommandPalette from '@/components/CommandPalette.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import MobileMenu from '@/components/MobileMenu.vue'
import ThemeMenu from '@/components/ThemeMenu.vue'
import { Button } from '@/components/ui/button'
import { TooltipProvider } from '@/components/ui/tooltip'
import { usePolling } from '@/composables/usePolling'
import { session } from '@/lib/session'
import { SOURCE_URL } from '@/lib/source'

const { data: info } = usePolling<{ Version: string }>('/api/info/x', 3_600_000)
const searchOpen = ref(false)
const searchKey = /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘K' : 'Ctrl K'
</script>

<template>
  <TooltipProvider :delay-duration="0">
    <div class="flex min-h-svh">
      <aside class="ink sticky top-0 flex h-svh w-64 shrink-0 flex-col max-md:hidden">
        <div class="flex flex-col gap-4 px-3 pt-4 pb-3">
          <RouterLink to="/" class="focus-visible:ring-ring flex items-center gap-3 rounded-lg px-2 py-1 text-lg font-semibold tracking-tight outline-none focus-visible:ring-2"><AppLogo class="size-8" /> Connector</RouterLink>
          <Button variant="outline" class="text-muted-foreground justify-start font-normal" @click="searchOpen = true">
            <SearchIcon data-icon="inline-start" /> Search
            <kbd class="ml-auto font-mono text-xs">{{ searchKey }}</kbd>
          </Button>
        </div>
        <AppMenu class="min-h-0 flex-1 overflow-y-auto px-3 pb-4 [scrollbar-width:thin]" />
        <div class="flex items-center gap-1 border-t px-3 py-2.5">
          <AccountMenu />
          <span v-if="session.authEnabled" class="min-w-0 truncate text-sm">{{ session.username }}</span>
          <div class="ml-auto"><ThemeMenu /></div>
        </div>
      </aside>
      <div class="flex min-w-0 flex-1 flex-col">
        <header class="ink sticky top-0 z-20 flex items-center gap-1 px-3 py-2 md:hidden">
          <MobileMenu />
          <RouterLink to="/" class="mr-auto flex items-center gap-2.5 pl-1 text-lg font-semibold tracking-tight"><AppLogo class="size-7" /> Connector</RouterLink>
          <Button variant="ghost" size="icon" class="text-muted-foreground" aria-label="Search pages and hosts" @click="searchOpen = true"><SearchIcon class="size-4.75" /></Button>
          <ThemeMenu />
          <AccountMenu />
        </header>
        <main class="bg-background flex flex-1 flex-col px-4 pt-6 pb-8 md:px-[clamp(1.25rem,2.6vw,2.25rem)] md:pt-8">
          <div class="mx-auto flex w-full max-w-[82.5rem] flex-1 flex-col gap-6">
            <RouterView />
          </div>
          <footer class="text-muted-foreground mx-auto mt-10 w-full max-w-[82.5rem] text-xs">
            Connector {{ info?.Version }} ·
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
