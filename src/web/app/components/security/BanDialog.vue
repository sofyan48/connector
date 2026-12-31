<script lang="ts">
export interface BanRequest {
  /** Empty to ask for it */
  ip: string
  reason?: string
}
</script>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import FormDialog from '@/components/common/FormDialog.vue'
import SelectField from '@/components/common/SelectField.vue'
import TextField from '@/components/common/TextField.vue'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

/** Bans an address, or changes its ban. It is open while there is a request */
const request = defineModel<BanRequest>()
const emit = defineEmits<{ banned: [] }>()

const hour = 60
const day = 24 * hour
const durations = [
  { value: String(hour), label: '1 hour' },
  { value: String(day), label: '1 day' },
  { value: String(7 * day), label: '7 days' },
  { value: String(30 * day), label: '30 days' },
  { value: '0', label: 'Permanent' },
  { value: 'other', label: 'Other duration' },
]
const units = [
  { value: 1, label: 'Minutes' },
  { value: hour, label: 'Hours' },
  { value: day, label: 'Days' },
]
const form = reactive({ ip: '', reason: '', duration: String(day), amount: 12 as number | string, unit: hour })
/** Kept while the dialog fades out */
const address = ref('')
watch(request, (value) => {
  if (!value) return
  address.value = value.ip
  Object.assign(form, { ip: value.ip, reason: value.reason ?? '', duration: String(day) })
})
const open = computed({ get: () => !!request.value, set: value => !value && (request.value = undefined) })

async function submit() {
  const minutes = form.duration === 'other' ? Math.trunc(Number(form.amount) * form.unit) : Number(form.duration)
  const label = durations.find(item => item.value === form.duration)!.label
  const unit = units.find(item => item.value === form.unit)!.label.toLowerCase()
  const period = minutes === 0 ? 'permanently' : `for ${form.duration === 'other' ? `${form.amount} ${unit}` : label}`
  const ip = form.ip.trim()
  const done = await run(() => api.post('/api/scanprotect/ban', { ip, minutes, reason: form.reason }), `${ip} banned ${period}`)
  if (done) emit('banned')
  return done
}
</script>

<template>
  <FormDialog v-model:open="open" :title="address ? `Ban ${address}` : 'Ban an address'" description="All hosts refuse the requests of this address." action="Ban" :submit="submit">
    <TextField v-if="!address" v-model="form.ip" label="IP address" required spellcheck="false" class="font-mono" placeholder="203.0.113.7" />
    <SelectField v-model="form.duration" label="Duration" :options="durations" :description="form.duration === '0' ? 'Until you unban it. Addresses often change hands, so a limited time is usually better.' : undefined" />
    <div v-if="form.duration === 'other'" class="grid grid-cols-2 gap-4">
      <TextField v-model="form.amount" type="number" min="1" step="1" required label="Amount" />
      <SelectField v-model="form.unit" label="Unit" :options="units" />
    </div>
    <TextField v-model="form.reason" label="Reason (optional)" maxlength="100" />
  </FormDialog>
</template>
