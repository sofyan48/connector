<script setup lang="ts">
import { BadgeCheckIcon, CircleCheckIcon, DownloadIcon, FileWarningIcon, RefreshCwIcon, StarIcon, Trash2Icon, UploadIcon } from '@lucide/vue'
import { reactive, ref } from 'vue'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import ExpiryBar from '@/components/common/ExpiryBar.vue'
import FileField from '@/components/common/FileField.vue'
import FormDialog from '@/components/common/FormDialog.vue'
import IconButton from '@/components/common/IconButton.vue'
import IconTile from '@/components/common/IconTile.vue'
import ListPager from '@/components/common/ListPager.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePagedList } from '@/composables/usePagedList'
import { useResource } from '@/composables/useResource'
import { run, saveFile } from '@/lib/action'
import { api, withQuery } from '@/lib/api'
import { useAcmeStore } from '@/stores/acme'

interface Certificate {
  Domain: string
  Filename: string
  LastModifiedDate: string
  ExpireDate: string
  RemainingDays: number
  UseDNS: boolean
  IsFallback: boolean
}
const acme = useAcmeStore()
const certificates = usePagedList<Certificate>('/api/cert/list')
const { data: fallback, reload: reloadFallback } = useResource(() => api.get<{ DefaultPubExists: boolean, DefaultPriExists: boolean }>('/api/cert/checkDefault'))

async function change(action: () => Promise<unknown>, message: string) {
  const done = await run(action, message)
  if (done) {
    certificates.reload()
    reloadFallback()
  }
  return done
}

const uploadOpen = ref(false)
const form = reactive({ domain: '', certificate: '', key: '' })
const forFallback = ref(false)
function upload(isFallback = false) {
  forFallback.value = isFallback
  Object.assign(form, { domain: '', certificate: '', key: '' })
  uploadOpen.value = true
}
async function readInto(field: 'certificate' | 'key', files: File[]) {
  form[field] = await files[0]?.text() ?? ''
  if (field === 'certificate') await detectName()
}
async function detectName() {
  if (!form.certificate.trim() || forFallback.value) return
  try {
    const name = await api.post<string>('/api/cert/getCommonName', { cert: form.certificate })
    if (name) form.domain = name.trim().replace(/^\*\./, '')
  }
  catch {
    // The user may still be pasting it
  }
}
function submitUpload() {
  return change(async () => {
    if (!form.certificate.includes('-----BEGIN') || !form.key.includes('-----BEGIN')) throw new Error('Certificate and key have to be in PEM format')
    const domain = forFallback.value ? 'default' : form.domain.trim()
    for (const [ktype, content] of [['pub', form.certificate], ['pri', form.key]] as const) {
      const data = new FormData()
      data.append('file', new Blob([`${content.trim()}\n`]), ktype === 'pub' ? 'cert.pem' : 'cert.key')
      await api.upload(withQuery('/api/cert/upload', { ktype, domain }), data)
    }
  }, 'Certificate uploaded')
}

const domainOf = (certificate: Certificate) => certificate.Filename.replace('_.', '*.')
async function renew(certificate: Certificate) {
  await change(() => acme.requestCertificate([domainOf(certificate)], certificate.UseDNS), 'Certificate renewed')
}
async function download(certificate: Certificate) {
  await run(async () => {
    await api.get('/api/cert/download', { seek: true, certname: certificate.Filename })
    location.assign(withQuery('/api/cert/download', { certname: certificate.Filename }))
  })
}
async function setFallback(certificate: Certificate) {
  await change(() => api.post('/api/cert/setDefault', { certname: certificate.Filename }), 'Fallback certificate updated')
}
async function remove(certificate: Certificate) {
  if (await confirm({ title: `Delete the certificate ${certificate.Filename}?`, description: 'The certificate and its private key are removed. This cannot be undone.', action: 'Delete certificate' }))
    await change(() => api.post('/api/cert/delete', { domain: certificate.Filename }), 'Certificate deleted')
}

const convert = reactive({ first: '', second: '', name: 'domain.pem' })
function mergeCertificates() {
  saveFile(convert.name.trim() || 'export.pem', `${convert.first}\n${convert.second}`)
}
</script>

<template>
  <PageHeader title="TLS / SSL" description="Certificates for HTTPS. Connector picks the matching one for each host.">
    <Button variant="outline" as-child><RouterLink to="/acme">Request with ACME</RouterLink></Button>
    <Button @click="upload()"><UploadIcon data-icon="inline-start" /> Upload certificate</Button>
  </PageHeader>

  <SectionCard title="Certificates">
    <SearchInput v-model="certificates.search" placeholder="Search certificates" />
    <DataTable :columns="['Name', 'Domain', 'Expires', 'Updated', '']" :rows="certificates.rows" :error="certificates.error" :row-key="row => row.Filename" :empty="certificates.search ? 'No certificate matches your search' : 'No certificate. Request one with ACME or upload your own.'">
      <template #default="{ row }">
        <TableCell>
          <div class="flex items-center gap-3">
            <IconTile small :icon="row.RemainingDays > 30 ? BadgeCheckIcon : FileWarningIcon" :tone="row.RemainingDays <= 0 ? 'destructive' : row.RemainingDays <= 30 ? 'warning' : 'success'" />
            <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
              <span class="font-semibold">{{ row.Filename }}</span>
              <Badge v-if="row.IsFallback" variant="info">Fallback</Badge>
              <Badge v-if="row.UseDNS" variant="violet">DNS challenge</Badge>
            </div>
          </div>
        </TableCell>
        <TableCell class="font-mono text-[0.8125rem]">{{ row.Domain }}</TableCell>
        <TableCell>
          <ExpiryBar :days="row.RemainingDays" :date="row.ExpireDate" />
        </TableCell>
        <TableCell class="text-muted-foreground text-[0.8125rem]">{{ row.LastModifiedDate }}</TableCell>
        <TableCell>
          <div class="flex justify-end gap-1.5">
            <ActionButton variant="success" size="sm" :action="() => renew(row)">
              <template #icon><RefreshCwIcon data-icon="inline-start" /></template>
              Renew
            </ActionButton>
            <IconButton v-if="!row.IsFallback" :icon="StarIcon" label="Use as fallback" @click="setFallback(row)" />
            <IconButton :icon="DownloadIcon" label="Download" @click="download(row)" />
            <IconButton :icon="Trash2Icon" label="Delete" variant="destructive-soft" @click="remove(row)" />
          </div>
        </TableCell>
      </template>
    </DataTable>
    <ListPager v-model:page="certificates.page" v-model:size="certificates.pageSize" :total="certificates.total" :pages="certificates.pages" />
  </SectionCard>

  <Columns>
    <SectionCard title="Fallback certificate" description="Used when no other certificate matches the requested host.">
      <Notice v-if="fallback && !(fallback.DefaultPubExists && fallback.DefaultPriExists)" kind="warning">
        {{ fallback.DefaultPubExists ? 'The private key is missing.' : fallback.DefaultPriExists ? 'The certificate is missing.' : 'There is no fallback certificate.' }}
        Upload one, or use one of the certificates above.
      </Notice>
      <p v-else-if="fallback" class="bg-success-soft text-success flex items-center gap-3 rounded-xl px-4 py-3.5"><CircleCheckIcon class="size-4.5 shrink-0" /> A fallback certificate and its private key are installed.</p>
      <template #footer>
        <Button variant="outline" @click="upload(true)">Upload fallback certificate</Button>
      </template>
    </SectionCard>

    <SectionCard title="Merge certificate files" description="Some providers give you two .cer files and a key. Merge the .cer files into the .pem file that Connector needs. The files stay in your browser.">
      <div class="grid gap-5 @sm:grid-cols-2">
        <FileField label="Root certificate" accept=".cer,.crt,.pem" @select="async files => convert.first = await files[0]?.text() ?? ''" />
        <FileField label="Intermediate certificate" accept=".cer,.crt,.pem" @select="async files => convert.second = await files[0]?.text() ?? ''" />
      </div>
      <TextField v-model="convert.name" label="File name" />
      <template #footer>
        <Button variant="outline" :disabled="!convert.first || !convert.second" @click="mergeCertificates">Merge and download</Button>
      </template>
    </SectionCard>
  </Columns>

  <FormDialog v-model:open="uploadOpen" wide :title="forFallback ? 'Upload fallback certificate' : 'Upload certificate'" description="Choose files or paste their content in PEM format." :submit="submitUpload">
    <FileField label="Certificate file" accept=".pem,.crt,.cer" @select="files => readInto('certificate', files)" />
    <TextField v-model="form.certificate" multiline rows="4" required label="Certificate" class="field-sizing-fixed font-mono text-xs" placeholder="-----BEGIN CERTIFICATE-----" spellcheck="false" @change="detectName" />
    <FileField label="Private key file" accept=".pem,.key" @select="files => readInto('key', files)" />
    <TextField v-model="form.key" multiline rows="4" required label="Private key" class="field-sizing-fixed font-mono text-xs" placeholder="-----BEGIN PRIVATE KEY-----" spellcheck="false" autocomplete="off" />
    <TextField v-if="!forFallback" v-model="form.domain" required label="Matching domain" placeholder="example.com" description="Also the file name. A wildcard certificate for *.example.com uses example.com." />
  </FormDialog>
</template>
