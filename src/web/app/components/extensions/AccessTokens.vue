<script lang="ts">
export interface AccessToken { ID: string, Name: string, Created: number, Expires: number, LastUsed: number, Expired: boolean }
/** Local time of a Unix time in seconds, where 0 means that there is none */
export const formatTime = (unix: number, none = '–') => unix ? new Date(unix * 1000).toLocaleString() : none
</script>

<script setup lang="ts">
import { CopyIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import DataTable from '@/components/common/DataTable.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { copyText, run } from '@/lib/action'
import { api } from '@/lib/api'

/** Access tokens of the MCP server or the Domain API */
const props = defineProps<{ path: string, tokens?: AccessToken[], placeholder: string, lifetimes: { value: string, label: string }[], defaultLifetime: string }>()
const emit = defineEmits<{ change: [] }>()

const open = ref(false)
const form = reactive({ name: '', days: props.defaultLifetime })
const created = ref('')
async function create() {
  const done = await run(async () => {
    created.value = (await api.post<{ Token: string }>(`${props.path}/token/create`, form)).Token
  })
  if (done) {
    form.name = ''
    emit('change')
  }
  return done
}
async function revoke(token: AccessToken) {
  if (!await confirm({ title: `Revoke ${token.Name}?`, description: 'Programs with this token lose access at once. This cannot be undone.', action: 'Revoke token' })) return
  if (await run(() => api.post(`${props.path}/token/revoke`, { id: token.ID }), 'Token revoked')) emit('change')
}
</script>

<template>
  <SectionCard title="Access tokens">
    <template #action><Button size="sm" @click="open = true"><PlusIcon data-icon="inline-start" /> Create token</Button></template>
    <DataTable :columns="['Name', 'Created', 'Expires', 'Last used', '']" :rows="tokens" :row-key="row => row.ID" empty="No token">
      <template #default="{ row }">
        <TableCell class="font-semibold break-words whitespace-normal">{{ row.Name }}</TableCell>
        <TableCell>{{ formatTime(row.Created) }}</TableCell>
        <TableCell>{{ formatTime(row.Expires, 'Never') }} <Badge v-if="row.Expired" variant="destructive">Expired</Badge></TableCell>
        <TableCell>{{ formatTime(row.LastUsed, 'Never') }}</TableCell>
        <TableCell><IconButton :icon="Trash2Icon" label="Revoke" destructive @click="revoke(row)" /></TableCell>
      </template>
    </DataTable>
    <FormDialog v-model:open="open" title="Create token" action="Create token" :submit="create">
      <TextField v-model="form.name" label="Name" required maxlength="64" :placeholder="placeholder" />
      <SelectField v-model="form.days" label="Lifetime" :options="lifetimes" />
    </FormDialog>
    <Dialog :open="!!created" @update:open="created = ''">
      <DialogContent>
        <DialogHeader><DialogTitle>Copy the token now</DialogTitle><DialogDescription>It cannot be shown again.</DialogDescription></DialogHeader>
        <code class="ink rounded-xl p-4 text-[0.8125rem] break-all">{{ created }}</code>
        <DialogFooter>
          <Button variant="outline" @click="copyText(created)"><CopyIcon data-icon="inline-start" /> Copy</Button>
          <Button @click="created = ''">Done</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </SectionCard>
</template>
