<script setup lang="ts">
import { ref } from 'vue'
import PageHeader from '@/components/common/PageHeader.vue'
import ForwardProxy from '@/components/tools/ForwardProxy.vue'
import IpScanner from '@/components/tools/IpScanner.vue'
import MdnsScanner from '@/components/tools/MdnsScanner.vue'
import PortScanner from '@/components/tools/PortScanner.vue'
import RouteTools from '@/components/tools/RouteTools.vue'
import WakeOnLan from '@/components/tools/WakeOnLan.vue'
import WebSsh from '@/components/tools/WebSsh.vue'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'

const tab = ref('discovery')
const portScanIp = ref('')
function scanPorts(ip: string) {
  portScanIp.value = ip
  tab.value = 'ports'
}
const labels = { discovery: 'Discovery', ports: 'Port scanner', routes: 'Ping and whois', connection: 'Connection' }
</script>

<template>
  <PageHeader title="Network tools" description="Find, check and reach servers in your network" />
  <!-- Keep the tabs mounted, so a scan is still there after a look at another tab -->
  <Tabs v-model="tab" :unmount-on-hide="false">
    <div class="-mx-4 overflow-x-auto px-4 md:mx-0 md:px-0">
      <TabsList><TabsTrigger v-for="(label, value) in labels" :key="value" :value="value">{{ label }}</TabsTrigger></TabsList>
    </div>
    <TabsContent value="discovery" class="flex flex-col gap-4"><MdnsScanner /><IpScanner @scan-ports="scanPorts" /></TabsContent>
    <TabsContent value="ports"><PortScanner :key="portScanIp" :ip="portScanIp" /></TabsContent>
    <TabsContent value="routes" class="flex flex-col gap-4"><RouteTools /></TabsContent>
    <TabsContent value="connection" class="grid items-start gap-4 *:min-w-0 xl:grid-cols-2"><WebSsh /><ForwardProxy /><WakeOnLan class="xl:col-span-2" /></TabsContent>
  </Tabs>
</template>
