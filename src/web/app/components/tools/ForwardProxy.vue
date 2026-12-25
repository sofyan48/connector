<script setup lang="ts">
import { ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { useResource } from '@/composables/useResource'
import { useSetting } from '@/composables/useSetting'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

const { value: enabled, error } = useSetting('/api/tools/fwdproxy/enable', 'enable', false, 'Forward proxy updated')
const port = ref<number | string>('')
useResource(async () => port.value = await api.get<number>('/api/tools/fwdproxy/port'))
const savePort = () => run(async () => {
  if (!(Number(port.value) >= 1024 && Number(port.value) <= 65535)) throw new Error('Enter a port from 1024 to 65535')
  await api.post('/api/tools/fwdproxy/port', { port: port.value })
}, 'Port updated')
</script>

<template>
  <SectionCard title="Forward proxy" description="A basic HTTP forward proxy, to reach web servers in another network">
    <Notice v-if="error" kind="error">{{ error }}</Notice>
    <SwitchField v-model="enabled" label="Enable the forward proxy" />
    <TextField v-model="port" type="number" min="1024" max="65535" label="Port" placeholder="5587" :description="`To use it with your domain, add a host with the target 127.0.0.1:${port || 5587}`" />
    <template #footer><ActionButton :action="savePort">Save port</ActionButton></template>
  </SectionCard>
</template>
