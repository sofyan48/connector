<script setup lang="ts">
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import type { HostForm } from '@/lib/proxy'

const form = defineModel<HostForm>('form', { required: true })
</script>

<template>
  <SectionCard title="WebSocket" description="WebSocket connections are detected and forwarded automatically.">
    <SwitchField v-model="form.enableWebSocket" label="Allow WebSocket" />
    <template v-if="form.enableWebSocket">
      <div class="grid items-start gap-5 @2xl:grid-cols-2">
        <div class="flex flex-col gap-5">
          <SwitchField v-model="form.enableTimeoutRefreshOnActivity" label="Refresh the timeout on activity" description="Each message restarts the timeout" />
          <SwitchField v-model="form.enableWebsocketRawForwarding" label="Raw byte forwarding" description="Pass data through without re-framing it, for upstreams that reject fragmented frames" />
        </div>
        <div class="flex flex-col gap-5">
          <TextField
            v-model="form.websocketTimeout"
            type="number"
            min="0"
            label="Timeout (seconds)"
            :description="form.enableTimeoutRefreshOnActivity ? 'Longest time without a message. 0 means 300 seconds.' : 'Longest lifetime of a connection. 0 means no limit.'"
          />
        </div>
      </div>
    </template>
  </SectionCard>
</template>
