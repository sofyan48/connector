<script setup lang="ts">
import { reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

const { data: supported } = useResource(() => api.get<boolean>('/api/tools/websshSupported'))
const form = reactive({ server: '', port: '' as number | string, username: '' })
const link = ref('')
async function connect() {
  link.value = ''
  // Open the window at once, as browsers block ones that open later
  const terminal = window.open('', '_blank', 'width=1000,height=640')
  terminal?.document.write('<title>Web SSH</title><p style="font-family:sans-serif">Starting the terminal...</p>')
  const done = await run(async () => {
    const server = form.server.trim()
    const port = Number(form.port || 22)
    if (!/^[a-z\d.:-]+$/i.test(server)) throw new Error('Enter a server name or an IP address')
    if (!(port >= 1 && port <= 65534)) throw new Error('Enter a port from 1 to 65534')
    const session = await api.post<string>('/api/tools/webssh', { ipaddr: server, port, username: form.username.trim() || 'root' }, 60_000)
    // The terminal needs a moment to start
    await new Promise(resolve => setTimeout(resolve, 3000))
    const url = `/web.ssh/${session}/`
    if (terminal && !terminal.closed) terminal.location.href = url
    else link.value = url
  })
  if (!done) terminal?.close()
}
</script>

<template>
  <SectionCard title="Web SSH" description="Connect to a server in the local network of this gateway">
    <Notice v-if="supported === false" kind="warning">Web SSH is not supported on this system.</Notice>
    <TextField v-model="form.server" label="Server name or IP address" placeholder="192.168.1.1" :disabled="supported === false" />
    <div class="grid gap-4 sm:grid-cols-2">
      <TextField v-model="form.port" type="number" min="1" max="65534" label="Port" placeholder="22" :disabled="supported === false" />
      <TextField v-model="form.username" label="Username" placeholder="root" autocomplete="off" :disabled="supported === false" />
    </div>
    <p class="text-muted-foreground text-sm">In the terminal, copy with Ctrl + Insert and paste with Shift + Insert.</p>
    <Notice v-if="link">The browser blocked the window. <a :href="link" target="_blank" rel="noopener">Open the terminal</a></Notice>
    <template #footer><ActionButton :disabled="!supported || !form.server.trim()" :action="connect">Connect</ActionButton></template>
  </SectionCard>
</template>
