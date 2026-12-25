<script setup lang="ts">
import { ref } from 'vue'
import Disclosure from '@/components/common/Disclosure.vue'
import SectionCard from '@/components/common/SectionCard.vue'

/** Examples next to the form that adds a host */
const examplesOpen = ref(true)
const examples = [
  { title: 'Domain', match: 'example.com', text: 'Requests for example.com go to the target.' },
  { title: 'Subdomain', match: 's1.example.com', text: 'Requests for s1.example.com go to the target.' },
  { title: 'Wildcard', match: '*.example.com', text: 'Requests for every subdomain go to the target, such as www.example.com and foo.bar.example.com.' },
]
</script>

<template>
  <SectionCard title="Help">
    <Disclosure v-model:open="examplesOpen" title="Matching keyword examples">
      <dl class="flex flex-col gap-3 pt-2 pl-6 text-sm">
        <div v-for="example in examples" :key="example.title">
          <dt class="font-medium">{{ example.title }}: <code>{{ example.match }}</code></dt>
          <dd class="text-muted-foreground">{{ example.text }}</dd>
        </div>
      </dl>
    </Disclosure>
    <Disclosure title="When does the target require TLS?">
      <div class="text-muted-foreground flex flex-col gap-2 pt-2 pl-6 text-sm">
        <p>Turn it on if the target only accepts HTTPS. It does not change how visitors connect to Connector.</p>
        <p>For example, with the domain mydomain.com and the target example.com:443, Connector sends the requests for mydomain.com to example.com over HTTPS.</p>
        <p>If the target has a self-signed certificate, also turn on “Ignore certificate errors”.</p>
      </div>
    </Disclosure>
    <Disclosure title="What is a sticky session?">
      <div class="text-muted-foreground flex flex-col gap-2 pt-2 pl-6 text-sm">
        <p>Requests from the same client always go to the same upstream. Use it for applications that keep their sessions on the server.</p>
        <p>It only has an effect with more than one upstream. To add more, create the host, open it from Hosts, and go to Upstreams.</p>
      </div>
    </Disclosure>
  </SectionCard>
</template>
