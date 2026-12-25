<script setup lang="ts">
import { LogOutIcon, PlusIcon, SearchIcon, UserIcon } from '@lucide/vue'
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import AppSidebar from '@/components/AppSidebar.vue'
import CommandPalette from '@/components/CommandPalette.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import ThemeMenu from '@/components/ThemeMenu.vue'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { SidebarInset, SidebarProvider, SidebarTrigger } from '@/components/ui/sidebar'
import { errorMessage } from '@/lib/api'
import { logout, session } from '@/lib/session'

const router = useRouter()
const searchOpen = ref(false)
const searchKey = /Mac|iPhone|iPad/.test(navigator.userAgent) ? '⌘K' : 'Ctrl K'

async function onLogout() {
  try {
    await logout()
    router.push('/login')
  }
  catch (e) {
    toast.error(errorMessage(e))
  }
}
</script>

<template>
  <SidebarProvider>
    <AppSidebar />
    <SidebarInset class="min-w-0">
      <header class="bg-background sticky top-0 z-10 flex h-14 items-center gap-2 border-b px-4">
        <SidebarTrigger />
        <Button variant="outline" class="min-w-0 flex-1 justify-start sm:max-w-80" @click="searchOpen = true">
          <SearchIcon data-icon="inline-start" />
          <span class="text-muted-foreground truncate">Search pages and hosts</span>
          <kbd class="text-muted-foreground ml-auto hidden font-sans text-xs sm:inline">{{ searchKey }}</kbd>
        </Button>
        <div class="ml-auto flex items-center gap-1">
          <ThemeMenu />
          <DropdownMenu v-if="session.authEnabled">
            <DropdownMenuTrigger as-child>
              <Button variant="ghost" size="icon" aria-label="Account">
                <UserIcon />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" class="w-48">
              <DropdownMenuGroup>
                <DropdownMenuLabel>{{ session.username }}</DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem @select="onLogout">
                  <LogOutIcon /> Log out
                </DropdownMenuItem>
              </DropdownMenuGroup>
            </DropdownMenuContent>
          </DropdownMenu>
          <Button as-child>
            <RouterLink to="/hosts/new" aria-label="Add host">
              <PlusIcon data-icon="inline-start" />
              <span class="hidden sm:inline">Add host</span>
            </RouterLink>
          </Button>
        </div>
      </header>
      <div class="mx-auto flex w-full max-w-7xl flex-col gap-4 p-4 md:p-6">
        <RouterView />
      </div>
    </SidebarInset>
    <CommandPalette v-model:open="searchOpen" />
    <ConfirmDialog />
  </SidebarProvider>
</template>
