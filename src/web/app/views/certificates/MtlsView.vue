<script setup lang="ts">
import { FileKeyIcon, PlusIcon, Trash2Icon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import CodePanel from '@/components/common/CodePanel.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import FileField from '@/components/common/FileField.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import IconTile from '@/components/common/IconTile.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import StepItem from '@/components/common/StepItem.vue'
import StepList from '@/components/common/StepList.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { copyText, run } from '@/lib/action'
import { api } from '@/lib/api'
import { hostPath } from '@/lib/proxy'

interface ClientCA {
  Name: string
  Subject: string
  CertCount: number
  IsCA: boolean
  /** Unix time in seconds */
  NotAfter: number
  Expired: boolean
  Fingerprint: string
  UsedBy: string[] | null
}
const { data: cas, error, reload } = useResource(async () => await api.get<ClientCA[] | null>('/api/mtls/list') ?? [])

const open = ref(false)
const form = reactive({ name: '', pem: '' })
function add() {
  Object.assign(form, { name: '', pem: '' })
  open.value = true
}
async function submit() {
  const done = await run(async () => {
    if (form.pem.includes('PRIVATE KEY')) throw new Error('This contains a private key. Only add the certificate of the CA.')
    await api.post('/api/mtls/add', { name: form.name.trim(), pem: form.pem })
  }, 'Client CA added')
  if (done) reload()
  return done
}
async function remove(ca: ClientCA) {
  if (!await confirm({ title: `Remove ${ca.Name}?`, description: 'Clients with a certificate of this CA are not trusted anymore.', action: 'Remove CA' })) return
  if (await run(() => api.post('/api/mtls/remove', { name: ca.Name }), 'Client CA removed')) reload()
}

const example = `# 1. Create the CA (add ca.crt here, keep ca.key private)
openssl req -x509 -newkey rsa:4096 -nodes -keyout ca.key -out ca.crt -days 3650 -subj "/CN=My Connector Client CA"

# 2. Create a client certificate for a device
openssl req -newkey rsa:2048 -nodes -keyout client.key -out client.csr -subj "/CN=my-phone"
printf "extendedKeyUsage=clientAuth" > ext.cnf
openssl x509 -req -in client.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out client.crt -days 825 -extfile ext.cnf

# 3. Bundle it for import into a phone or browser
openssl pkcs12 -export -inkey client.key -in client.crt -certfile ca.crt -out client.p12`
</script>

<template>
  <PageHeader title="mTLS" description="Only let in visitors with a client certificate from a CA you trust.">
    <template #badge><Badge variant="violet">Experimental</Badge></template>
    <Button @click="add"><PlusIcon data-icon="inline-start" /> Add client CA</Button>
  </PageHeader>

  <SectionCard title="Trusted client CAs">
    <DataTable :columns="['Name', 'Subject', 'Valid until', 'SHA-256 fingerprint', 'Used by', '']" :rows="cas" :error="error" :row-key="row => row.Name" empty="No client CA">
      <template #default="{ row }">
        <TableCell>
          <div class="flex items-center gap-3 font-semibold"><IconTile small :icon="FileKeyIcon" :tone="row.Expired ? 'destructive' : 'info'" /> {{ row.Name }}</div>
        </TableCell>
        <TableCell class="max-w-xs whitespace-normal">
          <span class="font-mono text-[0.8125rem]">{{ row.Subject }}</span>
          <span v-if="row.CertCount > 1" class="text-muted-foreground">(+{{ row.CertCount - 1 }} more)</span>
          <Badge v-if="!row.IsCA" variant="warning">Not a CA</Badge>
        </TableCell>
        <TableCell>
          {{ new Date(row.NotAfter * 1000).toLocaleDateString() }}
          <Badge v-if="row.Expired" variant="destructive">Expired</Badge>
        </TableCell>
        <TableCell>
          <button type="button" class="text-muted-foreground font-mono text-[0.8125rem] hover:underline" :title="row.Fingerprint" @click="copyText(row.Fingerprint)">{{ row.Fingerprint.slice(0, 16) }}…</button>
        </TableCell>
        <TableCell>
          <div class="flex flex-wrap gap-1">
            <RouterLink v-for="host in row.UsedBy" :key="host" :to="hostPath(host, 'tls')"><Badge variant="info">{{ host }}</Badge></RouterLink>
            <span v-if="!row.UsedBy?.length" class="text-muted-foreground">Not used</span>
          </div>
        </TableCell>
        <TableCell><IconButton :icon="Trash2Icon" label="Remove" destructive @click="remove(row)" /></TableCell>
      </template>
    </DataTable>
    <Notice v-if="cas?.some(ca => ca.Expired)" kind="warning">Clients with a certificate from an expired CA are rejected.</Notice>
  </SectionCard>

  <Columns>
    <SectionCard title="How it works">
      <StepList>
        <StepItem title="Add the CA"><p class="text-muted-foreground -mt-1.5">Add the public certificate of the CA that signed your client certificates.</p></StepItem>
        <StepItem title="Select it for a host"><p class="text-muted-foreground -mt-1.5">Open a host, go to its TLS tab and select that CA under Client certificate.</p></StepItem>
        <StepItem title="Install the client certificate"><p class="text-muted-foreground -mt-1.5">Install the client certificate, such as a .p12 file, on your phone or computer.</p></StepItem>
      </StepList>
    </SectionCard>
    <CodePanel title="Create a CA with OpenSSL" :code="example" />
  </Columns>

  <FormDialog v-model:open="open" wide title="Add client CA" action="Add CA" :submit="submit">
    <Notice kind="warning">Never add a private key here. Connector only needs the public certificate of the CA.</Notice>
    <TextField v-model="form.name" label="Name" required maxlength="64" placeholder="Home devices CA" />
    <FileField label="Certificate file" accept=".pem,.crt,.cer" @select="async files => form.pem = await files[0]?.text() ?? ''" />
    <TextField v-model="form.pem" multiline rows="6" required label="Certificate" class="field-sizing-fixed font-mono text-xs" placeholder="-----BEGIN CERTIFICATE-----" spellcheck="false" />
  </FormDialog>
</template>
