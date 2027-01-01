<script setup lang="ts">
import { Trash2Icon } from '@lucide/vue'
import { ref } from 'vue'
import { toast } from 'vue-sonner'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { TableCell } from '@/components/ui/table'
import type { Credential } from '@/lib/proxy'

/** Usernames and passwords for Basic Auth. Connector never sends the passwords it has stored. */
const credentials = defineModel<Credential[]>({ required: true })
const username = ref('')
const password = ref('')

function add() {
  if (!username.value || !password.value) return void toast.error('Enter a username and a password')
  if (credentials.value.some(credential => credential.username === username.value)) return void toast.error('This username already exists')
  credentials.value = [...credentials.value, { username: username.value, password: password.value }]
  username.value = ''
  password.value = ''
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <DataTable :columns="['Username', 'Password', '']" :rows="credentials" :row-key="row => row.username" empty="No credentials. Nobody can log in yet.">
      <template #default="{ row }">
        <TableCell>{{ row.username }}</TableCell>
        <TableCell class="text-muted-foreground">Hidden</TableCell>
        <TableCell>
          <IconButton :icon="Trash2Icon" label="Remove" variant="destructive-soft" @click="credentials = credentials.filter(c => c !== row)" />
        </TableCell>
      </template>
    </DataTable>
    <div class="flex flex-wrap gap-2" @keydown.enter.prevent="add">
      <Input v-model="username" class="w-auto min-w-0 flex-1 basis-32" aria-label="Username" placeholder="Username" autocomplete="off" />
      <Input v-model="password" class="w-auto min-w-0 flex-1 basis-32" type="password" aria-label="Password" placeholder="Password" autocomplete="new-password" />
      <Button type="button" variant="outline" @click="add">Add credential</Button>
    </div>
  </div>
</template>
