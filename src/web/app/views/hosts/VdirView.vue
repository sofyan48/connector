<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import PageHeader from '@/components/common/PageHeader.vue'
import SelectField from '@/components/common/SelectField.vue'
import Notice from '@/components/common/Notice.vue'
import VdirEditor from '@/components/hosts/VdirEditor.vue'
import { useHostsStore } from '@/stores/hosts'

const root = '(root)'
const route = useRoute()
const hosts = useHostsStore()
hosts.loadHosts()
const selected = ref(typeof route.query.host === 'string' ? route.query.host : root)
const options = computed(() => [
  { value: root, label: 'Default site' },
  ...hosts.names.map(name => ({ value: name, label: name })),
])
</script>

<template>
  <PageHeader title="Virtual Directory" description="Bring several servers together under one domain, each on its own path." />
  <Notice v-if="hosts.error" kind="error">{{ hosts.error }}</Notice>
  <div class="max-w-md">
    <SelectField v-model="selected" label="Host" :options="options" :description="selected === root ? 'Paths of the default site only work while it is set to Reverse proxy' : undefined" />
  </div>
  <VdirEditor :key="selected" :host="selected === root ? undefined : selected" />
</template>
