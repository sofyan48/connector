<script setup lang="ts">
import { Trash2Icon, XIcon } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import Columns from '@/components/common/Columns.vue'
import DataTable from '@/components/common/DataTable.vue'
import IconButton from '@/components/common/IconButton.vue'
import ListPager from '@/components/common/ListPager.vue'
import Notice from '@/components/common/Notice.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { TableCell } from '@/components/ui/table'
import { confirm } from '@/composables/useConfirm'
import { usePagedList } from '@/composables/usePagedList'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { countries, euCountries } from '@/lib/countries'
import { countryName } from '@/lib/format'

/** The blacklist or whitelist of an access rule */
const props = defineProps<{ kind: 'blacklist' | 'whitelist', rule: string }>()
const emit = defineEmits<{ changed: [] }>()
const base = `/api/${props.kind}`
const whitelist = props.kind === 'whitelist'

const { data: enabled, reload: reloadEnabled } = useResource(() => api.get<boolean>(`${base}/enable`, { id: props.rule }))
const { data: local, reload: reloadLocal } = useResource(async () => whitelist && await api.get<boolean>(`${base}/allowLocal`, { id: props.rule }))
const { data: codes, error: countryError, reload: reloadCountries } = useResource(async () => {
  const list = await api.get<(string | { CC: string })[] | null>(`${base}/list`, { type: 'country', id: props.rule })
  return (list ?? []).map(entry => (typeof entry === 'string' ? entry : entry.CC).toLowerCase())
})
const ips = usePagedList<string | { IP: string, Comment: string }>(`${base}/list`, { params: () => ({ type: 'ip', id: props.rule }) })
const ipRows = computed(() => ips.rows?.map(entry => typeof entry === 'string' ? { value: entry, comment: '' } : { value: entry.IP, comment: entry.Comment }))
function reloadSettings() {
  reloadEnabled()
  reloadLocal()
  reloadCountries()
}
function reload() {
  reloadSettings()
  ips.reload()
}
// The addresses follow the rule on their own
watch(() => props.rule, reloadSettings)
defineExpose({ reload })

const allEu = computed(() => !!codes.value && euCountries.every(code => codes.value!.includes(code)))
const shownCodes = computed(() => codes.value && [
  ...(allEu.value ? ['eu'] : []),
  ...codes.value.filter(code => !allEu.value || !euCountries.includes(code)).sort((a, b) => countryName(a).localeCompare(countryName(b))),
])
const nameOf = (code: string) => code === 'eu' ? 'European Union' : countryName(code)

async function setEnabled(enable?: boolean) {
  await run(() => api.post(`${base}/enable`, { enable: !!enable, id: props.rule }), `${whitelist ? 'Whitelist' : 'Blacklist'} ${enable ? 'enabled' : 'disabled'}`)
  reloadEnabled()
  emit('changed')
}
async function setLocal(enable?: boolean) {
  await run(() => api.post(`${base}/allowLocal`, { enable: !!enable, id: props.rule }), 'Setting updated')
  reloadLocal()
}

const country = ref('')
async function changeCountry(action: 'add' | 'remove', code: string) {
  const done = await run(() => api.post(`${base}/country/${action}`, { cc: code === 'eu' ? euCountries.join(',') : code, id: props.rule }), `${nameOf(code)} ${action === 'add' ? 'added' : 'removed'}`)
  reloadCountries()
  return done
}
async function addCountry() {
  if (country.value && await changeCountry('add', country.value)) country.value = ''
}

const ip = ref('')
const comment = ref('')
function looksValid(value: string) {
  const [address = '', prefix] = value.split('/')
  if (prefix !== undefined && !/^\d{1,3}$/.test(prefix)) return false
  if (address.includes(':')) return /^[\da-f:.*]+$/i.test(address) && Number(prefix ?? 0) <= 128
  const parts = address.split('.')
  return parts.length === 4 && Number(prefix ?? 0) <= 32 && parts.every(part => part === '*' || (/^\d{1,3}$/.test(part) && Number(part) <= 255) || /^\d+-\d+$|^\[\d+,\d+\]$/.test(part))
}
async function addIp() {
  const value = ip.value.trim().toLowerCase()
  if (!value) return
  if (!looksValid(value) && !await confirm({ title: 'Add this address anyway?', description: `${value} does not look like a valid IP address, wildcard or CIDR.`, action: 'Add', destructive: false })) return
  if (!await run(() => api.post(`${base}/ip/add`, { ip: value, comment: comment.value.trim(), id: props.rule }), `${value} added`)) return
  ip.value = ''
  comment.value = ''
  ips.reload()
  emit('changed')
}
async function removeIp(value: string) {
  await run(() => api.post(`${base}/ip/remove`, { ip: value, id: props.rule }), `${value} removed`)
  ips.reload()
  emit('changed')
}
function scope(value: string) {
  if (/^(127\.|0\.0\.0\.0|::1)/.test(value)) return 'This server'
  if (/^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.)/.test(value)) return 'LAN'
  return ''
}
</script>

<template>
  <SectionCard
    :title="whitelist ? 'Whitelist' : 'Blacklist'"
    :description="whitelist ? 'Only let in these countries and addresses. If the blacklist is enabled as well, it has priority and can narrow this down.' : 'Block these countries and addresses. To only allow a few regions, use the whitelist instead.'"
  >
    <div class="grid items-start gap-5" :class="{ '@2xl:grid-cols-2': whitelist }">
      <SwitchField :model-value="enabled" :label="whitelist ? 'Enable whitelist' : 'Enable blacklist'" @update:model-value="setEnabled" />
      <SwitchField v-if="whitelist" :model-value="local" label="Always allow LAN and loopback" description="Also requests from this server to its own public IP address" @update:model-value="setLocal" />
    </div>
  </SectionCard>

  <Columns>
    <SectionCard title="Countries">
      <template #description>
        Estimated from the IP address, so not always correct. <a class="underline" href="https://db-ip.com" target="_blank" rel="noopener">IP Geolocation by DB-IP</a>.
      </template>
      <form class="flex flex-wrap gap-2.5" @submit.prevent="addCountry">
        <NativeSelect v-model="country" aria-label="Country" class="min-w-0 flex-1 basis-48">
          <NativeSelectOption value="">Select a country</NativeSelectOption>
          <NativeSelectOption v-if="!allEu" value="eu">European Union (all countries)</NativeSelectOption>
          <template v-for="{ code, name } in countries" :key="code">
            <NativeSelectOption v-if="!codes?.includes(code)" :value="code">{{ name }}</NativeSelectOption>
          </template>
        </NativeSelect>
        <Button type="submit" variant="outline" :disabled="!country">Add country</Button>
      </form>
      <Notice v-if="countryError" kind="error">{{ countryError }}</Notice>
      <p v-else-if="shownCodes && !shownCodes.length" class="text-muted-foreground py-4 text-center">No country</p>
      <ul v-else class="flex flex-wrap gap-2">
        <li v-for="code in shownCodes" :key="code" class="flex h-9.5 items-center rounded-lg pl-3 font-medium" :class="whitelist ? 'bg-success-soft text-success' : 'bg-destructive-soft text-destructive'">
          {{ nameOf(code) }}
          <button type="button" class="focus-visible:ring-ring flex size-9.5 items-center justify-center rounded-lg outline-none hover:opacity-70 focus-visible:ring-2" :aria-label="`Remove ${nameOf(code)}`" @click="changeCountry('remove', code)"><XIcon class="size-4" /></button>
        </li>
      </ul>
    </SectionCard>

    <SectionCard title="IP addresses" description="An address (192.0.2.4 or 2001:db8::1), a wildcard (172.164.*.*) or a CIDR (198.51.100.0/24).">
      <form class="flex flex-wrap gap-2.5" @submit.prevent="addIp">
        <Input v-model="ip" aria-label="IP address" placeholder="198.51.100.0/24" class="w-auto font-mono min-w-0 flex-1 basis-48" />
        <Input v-if="whitelist" v-model="comment" aria-label="Remarks" placeholder="Remarks (optional)" class="w-auto min-w-0 flex-1 basis-48" />
        <Button type="submit" variant="outline" :disabled="!ip.trim()">Add address</Button>
      </form>
      <SearchInput v-model="ips.search" placeholder="Search addresses" />
      <DataTable :columns="whitelist ? ['Address', 'Remarks', ''] : ['Address', '']" :rows="ipRows" :error="ips.error" :row-key="row => row.value" :empty="ips.search ? 'No address matches your search' : 'No IP address'">
        <template #default="{ row }">
          <TableCell>
            <span class="font-mono text-[0.8125rem] font-medium">{{ row.value }}</span>
            <Badge v-if="scope(row.value)" variant="secondary" class="ml-2">{{ scope(row.value) }}</Badge>
          </TableCell>
          <TableCell v-if="whitelist" class="whitespace-normal">{{ row.comment }}</TableCell>
          <TableCell><IconButton :icon="Trash2Icon" :label="`Remove ${row.value}`" variant="destructive-soft" @click="removeIp(row.value)" /></TableCell>
        </template>
      </DataTable>
      <ListPager v-model:page="ips.page" v-model:size="ips.pageSize" :total="ips.total" :pages="ips.pages" />
    </SectionCard>
  </Columns>
</template>
