<script setup lang="ts">
import { useRoute } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import AuthUsers from '@/components/sso/AuthUsers.vue'
import ForwardAuth from '@/components/sso/ForwardAuth.vue'
import LoginPage from '@/components/sso/LoginPage.vue'
import OAuth2 from '@/components/sso/OAuth2.vue'
import ConnectorAuth from '@/components/sso/ConnectorAuth.vue'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

/** A link can open a tab, such as /sso?tab=users */
const { query } = useRoute()
const tabs = [
  { value: 'forward', label: 'Forward Auth', component: ForwardAuth },
  { value: 'oauth2', label: 'OAuth 2.0', component: OAuth2 },
  { value: 'connector', label: 'Connector Auth', component: ConnectorAuth },
  { value: 'users', label: 'Host users', component: AuthUsers },
  { value: 'login', label: 'Login page', component: LoginPage },
]
const initial = tabs.find(({ value }) => value === query.tab)?.value ?? 'forward'
</script>

<template>
  <PageHeader title="SSO / OAuth2" description="Login providers for your hosts. Select one in the Security tab of a host." />
  <Tabs :default-value="initial">
    <div class="-mx-4 overflow-x-auto px-4 md:mx-0 md:px-0">
      <TabsList><TabsTrigger v-for="tab in tabs" :key="tab.value" :value="tab.value">{{ tab.label }}</TabsTrigger></TabsList>
    </div>
    <TabsContent v-for="tab in tabs" :key="tab.value" :value="tab.value" class="flex flex-col gap-5"><component :is="tab.component" /></TabsContent>
  </Tabs>
</template>
