<script setup lang="ts">
import { CopyIcon, EthernetPortIcon } from '@lucide/vue'
import IconButton from '@/components/common/IconButton.vue'
import IconTile from '@/components/common/IconTile.vue'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useResource } from '@/composables/useResource'
import { copyText } from '@/lib/action'
import { api } from '@/lib/api'

const { data, error, loading, reload } = useResource(async () => await api.get<{ Name: string, ID: number, IPs: string[] | null }[] | null>('/api/stats/listnic') ?? [])
</script>

<template>
  <PageHeader title="Network interfaces" description="Network interfaces of this server"><Button variant="outline" :disabled="loading" @click="reload">Refresh</Button></PageHeader>
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Skeleton v-else-if="!data" class="h-64" />
  <Notice v-else-if="!data.length" title="No network interface found" />
  <ul v-else class="grid gap-5 sm:grid-cols-2 xl:grid-cols-3">
    <li v-for="row in data" :key="row.ID" class="min-w-0">
      <Card class="h-full gap-4 px-5 sm:px-6">
        <div class="flex items-center gap-3.5">
          <IconTile :icon="EthernetPortIcon" :tone="row.IPs?.length ? 'info' : 'muted'" />
          <div class="min-w-0">
            <h2 class="text-[1.0625rem] font-semibold wrap-anywhere">{{ row.Name }}</h2>
            <p class="text-muted-foreground text-[0.8125rem]">Interface {{ row.ID }}</p>
          </div>
        </div>
        <ul v-if="row.IPs?.length" class="flex flex-col gap-2">
          <li v-for="ip in row.IPs" :key="ip" class="bg-field flex items-center justify-between gap-2 rounded-lg border py-0.5 pr-1 pl-3">
            <span class="font-mono text-[0.8125rem] break-all">{{ ip }}</span>
            <IconButton :icon="CopyIcon" :label="`Copy ${ip}`" @click="copyText(ip)" />
          </li>
        </ul>
        <p v-else class="text-muted-foreground">Not connected</p>
      </Card>
    </li>
  </ul>
</template>
