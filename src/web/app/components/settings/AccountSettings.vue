<script setup lang="ts">
import { reactive } from 'vue'
import FormCard from './FormCard.vue'
import Notice from '@/components/common/Notice.vue'
import TextField from '@/components/common/TextField.vue'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'

const { data: userCount } = useResource(() => api.get<number>('/api/auth/userCount'))
const form = reactive({ oldPassword: '', newPassword: '', confirmPassword: '' })
async function save() {
  const done = await run(async () => {
    if (form.newPassword !== form.confirmPassword) throw new Error('The new passwords are not the same')
    await api.post('/api/auth/changePassword', form)
  }, 'Password updated')
  if (done) Object.assign(form, { oldPassword: '', newPassword: '', confirmPassword: '' })
}
</script>

<template>
  <Notice v-if="userCount === 0">Connector runs with -noauth=true, so there is no account.</Notice>
  <FormCard v-else title="Change password" action="Change password" :submit="save">
    <div class="grid gap-5 @2xl:grid-cols-3">
      <TextField v-model="form.oldPassword" type="password" label="Current password" required autocomplete="current-password" />
      <TextField v-model="form.newPassword" type="password" label="New password" required autocomplete="new-password" />
      <TextField v-model="form.confirmPassword" type="password" label="New password again" required autocomplete="new-password" />
    </div>
  </FormCard>
</template>
