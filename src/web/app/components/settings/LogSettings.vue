<script setup lang="ts">
import { reactive } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Notice from '@/components/common/Notice.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import FormCard from './FormCard.vue'

const form = reactive({ enabled: false, maxSize: '0', maxBackups: 16 as number | string, compress: false })
const { error } = useResource(async () => {
  const config = await api.get<typeof form>('/api/logger/config')
  Object.assign(form, config, { maxBackups: config.maxBackups || 16 })
})
const save = () => run(async () => {
  if (!/^\d+[KMG]?$/i.test(form.maxSize.trim())) throw new Error('Enter a size such as 200M, 10K or 500')
  await api.postJson('/api/logger/config', { ...form, maxSize: form.maxSize.trim(), maxBackups: Number(form.maxBackups) || 16 })
}, 'Log settings updated')
const rotate = () => run(() => api.get('/api/log/rotate/trigger', {}, 60_000), 'Log rotated')
</script>

<template>
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <FormCard title="Log rotation" action="Save" :submit="save">
    <p class="text-sm">Read and download the log files in <RouterLink class="underline" to="/logs">Logs</RouterLink>.</p>
    <div class="grid items-start gap-5 @2xl:grid-cols-2">
      <div class="flex flex-col gap-5">
        <SwitchField v-model="form.enabled" label="Rotate the log" description="Start a new file when the current one is too large" />
        <SwitchField v-model="form.compress" label="Compress old files" />
      </div>
      <div class="flex flex-col gap-5">
        <TextField v-model="form.maxSize" label="Largest size of a file" placeholder="200M" description="A number of bytes, or with K, M or G. 0 turns the limit off." />
        <TextField v-model="form.maxBackups" type="number" min="1" label="Old files to keep" />
      </div>
    </div>
    <template #actions><ActionButton variant="outline" :action="rotate">Rotate now</ActionButton></template>
  </FormCard>
</template>
