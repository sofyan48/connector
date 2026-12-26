<script setup lang="ts">
import { LogOutIcon, UserIcon } from '@lucide/vue'
import { useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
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
import { errorMessage } from '@/lib/api'
import { logout, session } from '@/lib/session'

const router = useRouter()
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
  <DropdownMenu v-if="session.authEnabled">
    <DropdownMenuTrigger as-child>
      <Button variant="ghost" size="icon" class="text-muted-foreground" aria-label="Account">
        <UserIcon class="size-4.75" />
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
</template>
