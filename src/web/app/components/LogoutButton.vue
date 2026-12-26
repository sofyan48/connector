<script setup lang="ts">
import { LogOutIcon } from '@lucide/vue'
import { ref } from 'vue'
import { useRouter } from 'vue-router'
import { toast } from 'vue-sonner'
import { Button } from '@/components/ui/button'
import { errorMessage } from '@/lib/api'
import { useSessionStore } from '@/stores/session'

const router = useRouter()
const session = useSessionStore()
const pending = ref(false)
async function onLogout() {
  pending.value = true
  try {
    await session.logout()
    router.push('/login')
  }
  catch (e) {
    toast.error(errorMessage(e))
  }
  finally {
    pending.value = false
  }
}
</script>

<template>
  <Button v-if="session.authEnabled" variant="ghost" size="icon" class="text-muted-foreground" aria-label="Log out" :title="`Log out ${session.username}`" :disabled="pending" @click="onLogout">
    <LogOutIcon class="size-4.75" />
  </Button>
</template>
