<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import AccountSettings from '@/components/settings/AccountSettings.vue'
import AddressTools from '@/components/settings/AddressTools.vue'
import LogSettings from '@/components/settings/LogSettings.vue'
import SupporterList from '@/components/settings/SupporterList.vue'
import SystemSettings from '@/components/settings/SystemSettings.vue'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

const route = useRoute()
const router = useRouter()
const tabs = [
  { value: 'account', label: 'Account', component: AccountSettings },
  { value: 'system', label: 'System and backup', component: SystemSettings },
  { value: 'log', label: 'Log rotation', component: LogSettings },
  { value: 'addresses', label: 'IP tools', component: AddressTools },
  { value: 'supporters', label: 'Supporters', component: SupporterList },
]
const tab = computed({
  get: () => tabs.find(({ value }) => value === route.params.tab)?.value ?? 'account',
  set: value => void router.replace(`/utilities/${value}`),
})
</script>

<template>
  <PageHeader title="Utilities" description="Account, backups and tools for this server" />
  <Tabs v-model="tab">
    <div class="-mx-4 overflow-x-auto px-4 md:mx-0 md:px-0">
      <TabsList><TabsTrigger v-for="item in tabs" :key="item.value" :value="item.value">{{ item.label }}</TabsTrigger></TabsList>
    </div>
    <TabsContent v-for="item in tabs" :key="item.value" :value="item.value" class="flex flex-col gap-5"><component :is="item.component" /></TabsContent>
  </Tabs>
</template>
