<script setup lang="ts">
import { reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import TextField from '@/components/common/TextField.vue'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { api, errorMessage } from '@/lib/api'

/** Checks whether a CA can reach this server */
const open = defineModel<boolean>('open', { required: true })
const domain = ref('')
const steps = [
  { title: 'Connector listens on port 80 or 443', hint: 'ACME only works on port 80, or on port 443 with a redirect from port 80.', ok: 'Connector listens on a supported port.', failed: 'Nothing listens on port 80. Change the port on the Ingress page.' },
  { title: 'The server is reachable from the internet', hint: 'Behind a home router, forward the external ports 80 and 443 to this server.', ok: 'The server is reachable on its public IP address.', failed: 'The server is not reachable on its public IP address. Check port forwarding and the firewall.' },
  { title: 'The domain points to this server', hint: 'New DNS records can take 5 to 10 minutes to work.', ok: 'The domain is reachable.', failed: 'The domain works, but no HTTP server answers. Check its IP address and any proxy in front of Connector.' },
]
const results = reactive<Record<number, { ok: boolean, text: string }>>({})

async function check(index: number) {
  const step = steps[index]!
  try {
    const ok = await api.get<boolean>('/api/acme/wizard', { step: index + 1, domain: index === 2 ? domain.value.trim() : undefined }, 60_000)
    results[index] = { ok, text: ok ? step.ok : step.failed }
  }
  catch (e) {
    results[index] = { ok: false, text: errorMessage(e) }
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-xl">
      <DialogHeader>
        <DialogTitle>Check your setup</DialogTitle>
        <DialogDescription>Without a DNS challenge, the certificate authority has to reach this server. These checks need an internet connection.</DialogDescription>
      </DialogHeader>
      <ol class="flex flex-col gap-5">
        <li v-for="(step, index) in steps" :key="step.title" class="flex flex-wrap items-start gap-3">
          <div class="flex min-w-0 flex-1 basis-64 flex-col gap-1 text-sm">
            <h3 class="font-medium">{{ index + 1 }}. {{ step.title }}</h3>
            <p class="text-muted-foreground">{{ step.hint }}</p>
            <TextField v-if="index === 2" v-model="domain" label="Domain" placeholder="dev.example.com" class="max-w-sm" />
            <p v-if="results[index]" role="status" :class="results[index].ok ? 'text-success' : 'text-destructive'">{{ results[index].text }}</p>
          </div>
          <ActionButton variant="outline" size="sm" :disabled="index === 2 && !domain.trim()" :action="() => check(index)">Check</ActionButton>
        </li>
      </ol>
    </DialogContent>
  </Dialog>
</template>
