<script setup lang="ts">
import Columns from '@/components/common/Columns.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SelectField from '@/components/common/SelectField.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { loadBalanceAlgorithms, type HostForm, type ProxyHost } from '@/lib/proxy'
import TrafficFlow from './TrafficFlow.vue'
import UpstreamEditor from './UpstreamEditor.vue'

defineProps<{ host: ProxyHost }>()
defineEmits<{ changed: [] }>()
const form = defineModel<HostForm>('form', { required: true })
</script>

<template>
  <Columns aside>
    <UpstreamEditor :host="host" @changed="$emit('changed')" />

    <SectionCard title="Load balancing and compatibility">
      <SelectField v-model="form.lbAlgorithm" label="Algorithm" :options="loadBalanceAlgorithms" :description="loadBalanceAlgorithms.find(({ value }) => value === form.lbAlgorithm)?.description" />
      <SwitchField v-model="form.ss" label="Sticky sessions" description="Keep sending a client to the same upstream" />
      <SwitchField v-model="form.dChunkedEnc" label="Disable chunked transfer encoding" description="For upstreams with a legacy HTTP server, such as Proxmox or OpenCloud" />
      <SwitchField v-model="form.forceHTTP11" label="Force HTTP/1.1" description="Do not use HTTP/2 to the upstream" />
    </SectionCard>

    <TrafficFlow :host="host" />

    <SectionCard title="Uptime monitor" description="Checks the upstreams and stops using the ones that are offline.">
      <SwitchField v-model="form.monitorUptime" label="Monitor uptime" />
      <template v-if="form.monitorUptime">
        <TextField v-model="form.utmURI" label="Health check path (optional)" placeholder="/" description="Such as /identity for Plex, or /healthz" />
        <div class="grid gap-5 @lg:grid-cols-3">
          <SelectField v-model="form.utmMethod" label="Method" :options="['GET', 'HEAD', 'OPTIONS'].map(value => ({ value, label: value }))" />
          <TextField v-model="form.utmInterval" type="number" min="10" max="86400" placeholder="300" label="Interval (seconds)" />
          <TextField v-model="form.utmMaxRecords" type="number" min="1" max="10000" placeholder="288" label="Records to keep" />
        </div>
      </template>
    </SectionCard>
  </Columns>
</template>
