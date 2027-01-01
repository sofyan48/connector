<script setup lang="ts">
import { PencilIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import ValueList from '@/components/hosts/ValueList.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { splitList } from '@/lib/proxy'
import { useHostsStore } from '@/stores/hosts'

/** Users and group policies of Connector Auth */
interface User {
  id: string
  username: string
  email: string
  useGroupPolicy: boolean
  groupId: string
  allowedHosts: string[] | null
  enable2FA: boolean
}
interface Policy { id: string, name: string, description: string, allowedHosts: string[] | null }

const base = '/api/sso/zorxauth'
const { data: users, error: usersError, reload: reloadUsers } = useResource(async () => await api.get<User[] | null>(`${base}/users/list`) ?? [])
const { data: policies, error: policiesError, reload: reloadPolicies } = useResource(async () => await api.get<Policy[] | null>(`${base}/grouppolicy/list`) ?? [])
const hosts = useHostsStore()
hosts.loadHosts()

const userOpen = ref(false)
const user = ref<User>()
const userForm = reactive({ username: '', email: '', password: '', useGroupPolicy: false, groupId: '', allowedHosts: [] as string[] })
function editUser(target?: User) {
  user.value = target
  Object.assign(userForm, {
    username: target?.username ?? '',
    email: target?.email ?? '',
    password: '',
    useGroupPolicy: target?.useGroupPolicy ?? false,
    groupId: target?.groupId ?? '',
    allowedHosts: [...target?.allowedHosts ?? []],
  })
  userOpen.value = true
}
async function saveUser() {
  const done = await run(async () => {
    if (userForm.useGroupPolicy && !userForm.groupId) throw new Error('Select a group policy')
    const values = {
      email: userForm.email.trim(),
      password: userForm.password,
      useGroupPolicy: userForm.useGroupPolicy,
      groupId: userForm.useGroupPolicy ? userForm.groupId : '',
      allowedHosts: userForm.allowedHosts.join(', '),
    }
    const name = userForm.username.trim()
    if (user.value) await api.post(`${base}/users/update`, { ...values, username: user.value.username, newUsername: name })
    else await api.post(`${base}/users/create`, { ...values, username: name })
  }, user.value ? 'User updated' : 'User created')
  if (done) reloadUsers()
  return done
}
async function removeUser(target: User) {
  if (!await confirm({ title: `Delete ${target.username}?`, description: 'The user cannot log in anymore. This cannot be undone.', action: 'Delete user' })) return
  if (await run(() => api.post(`${base}/users/delete`, { username: target.username }), 'User deleted')) reloadUsers()
}
async function disable2fa(target: User) {
  if (!await confirm({ title: `Disable 2FA for ${target.username}?`, description: 'The user can log in without a code from an authenticator app.', action: 'Disable 2FA' })) return
  if (await run(() => api.post(`${base}/users/disable2fa`, { username: target.username }), '2FA disabled')) reloadUsers()
}

const policyOpen = ref(false)
const policy = ref<Policy>()
const policyForm = reactive({ name: '', description: '', allowedHosts: [] as string[] })
function editPolicy(target?: Policy) {
  policy.value = target
  Object.assign(policyForm, { name: target?.name ?? '', description: target?.description ?? '', allowedHosts: [...target?.allowedHosts ?? []] })
  policyOpen.value = true
}
async function savePolicy() {
  const values = { name: policyForm.name.trim(), description: policyForm.description.trim(), allowedHosts: policyForm.allowedHosts.join(', ') }
  const done = policy.value
    ? await run(() => api.post(`${base}/grouppolicy/update`, { ...values, id: policy.value!.id }), 'Group policy updated')
    : await run(() => api.post(`${base}/grouppolicy/create`, values), 'Group policy created')
  if (done) reloadPolicies()
  return done
}
async function removePolicy(target: Policy) {
  if (!await confirm({ title: `Delete ${target.name}?`, description: 'Users with this policy use their own allowed hosts instead.', action: 'Delete policy' })) return
  if (await run(() => api.post(`${base}/grouppolicy/delete`, { id: target.id }), 'Group policy deleted')) {
    reloadPolicies()
    reloadUsers()
  }
}
const hostList = (list: string[] | null) => list?.length ? list.join(', ') : 'All hosts'
function access(target: User) {
  if (!target.useGroupPolicy || !target.groupId) return hostList(target.allowedHosts)
  return policies.value?.find(p => p.id === target.groupId)?.name ?? 'Invalid policy'
}
</script>

<template>
  <Columns>
    <SectionCard title="Host users">
      <template #description>They log in to your hosts and MCP, not to this panel. Your own login is under <RouterLink class="underline" to="/utilities/account">Account</RouterLink>.</template>
      <template #action><Button size="sm" @click="editUser()"><PlusIcon data-icon="inline-start" /> Add user</Button></template>
      <DataTable :columns="['Username', 'Email', 'Access', '']" :rows="users" :error="usersError" :row-key="row => row.id" empty="No user">
        <template #default="{ row }">
          <TableCell><span class="font-semibold">{{ row.username }}</span> <Badge v-if="row.enable2FA" variant="success">2FA</Badge></TableCell>
          <TableCell>{{ row.email || '–' }}</TableCell>
          <TableCell class="whitespace-normal">{{ access(row) }} <Badge v-if="row.useGroupPolicy" variant="violet">Policy</Badge></TableCell>
          <TableCell>
            <div class="flex justify-end gap-1.5">
              <Button v-if="row.enable2FA" variant="warning" size="sm" @click="disable2fa(row)">Disable 2FA</Button>
              <IconButton :icon="PencilIcon" variant="info" label="Edit" @click="editUser(row)" />
              <IconButton :icon="Trash2Icon" label="Delete" variant="destructive-soft" @click="removeUser(row)" />
            </div>
          </TableCell>
        </template>
      </DataTable>
    </SectionCard>

    <SectionCard title="Group policies" description="Access rules that several users share.">
      <template #action><Button size="sm" @click="editPolicy()"><PlusIcon data-icon="inline-start" /> Add policy</Button></template>
      <DataTable :columns="['Name', 'Description', 'Allowed hosts', '']" :rows="policies" :error="policiesError" :row-key="row => row.id" empty="No group policy">
        <template #default="{ row }">
          <TableCell class="font-semibold">{{ row.name }}</TableCell>
          <TableCell class="whitespace-normal">{{ row.description || '–' }}</TableCell>
          <TableCell class="whitespace-normal">{{ hostList(row.allowedHosts) }}</TableCell>
          <TableCell>
            <div class="flex justify-end gap-1.5">
              <IconButton :icon="PencilIcon" variant="info" label="Edit" @click="editPolicy(row)" />
              <IconButton :icon="Trash2Icon" label="Delete" variant="destructive-soft" @click="removePolicy(row)" />
            </div>
          </TableCell>
        </template>
      </DataTable>
    </SectionCard>
  </Columns>

  <FormDialog v-model:open="userOpen" :title="user ? `Edit ${user.username}` : 'Add host user'" :submit="saveUser">
    <TextField v-if="user" :model-value="user.id" readonly label="User ID" description="Sent to upstreams as the user ID header. It never changes." />
    <TextField v-model="userForm.username" label="Username" required autocomplete="off" />
    <TextField v-model="userForm.email" type="email" label="Email (optional)" autocomplete="off" />
    <TextField v-model="userForm.password" type="password" label="Password" :required="!user" autocomplete="new-password" :description="user && 'Leave empty to keep the current one'" />
    <SwitchField v-model="userForm.useGroupPolicy" label="Use a group policy" />
    <SelectField v-if="userForm.useGroupPolicy" v-model="userForm.groupId" label="Group policy" :options="[{ value: '', label: 'Select a policy' }, ...(policies ?? []).map(p => ({ value: p.id, label: p.name }))]" />
    <ValueList v-else label="Allowed hosts" :values="userForm.allowedHosts" :suggestions="hosts.names" :parse="splitList" placeholder="app.example.com" description="All hosts if the list is empty" :save="async values => { userForm.allowedHosts = values; return true }" />
  </FormDialog>
  <FormDialog v-model:open="policyOpen" :title="policy ? `Edit ${policy.name}` : 'Add group policy'" :submit="savePolicy">
    <TextField v-if="policy" :model-value="policy.id" readonly label="Group ID" description="Sent to upstreams as the group ID header. It never changes." />
    <TextField v-model="policyForm.name" label="Name" required />
    <TextField v-model="policyForm.description" label="Description (optional)" />
    <ValueList label="Allowed hosts" :values="policyForm.allowedHosts" :suggestions="hosts.names" :parse="splitList" placeholder="app.example.com" description="All hosts if the list is empty" :save="async values => { policyForm.allowedHosts = values; return true }" />
  </FormDialog>
</template>
