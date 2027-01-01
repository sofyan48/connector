<script setup lang="ts">
import { computed } from 'vue'
import Notice from '@/components/common/Notice.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import { useResource } from '@/composables/useResource'
import { api } from '@/lib/api'

/** The switch to ban attackers that the threat detection finds. Scan Protection does the banning, so it has to be on. */
defineProps<{ disabled?: boolean }>()
const ban = defineModel<boolean>({ required: true })

const { data: scan } = useResource(() => api.get<{ Settings: { Enabled: boolean, Preview: boolean } }>('/api/scanprotect/get'))
const scanIsOn = computed(() => scan.value?.Settings.Enabled && !scan.value.Settings.Preview)
</script>

<template>
  <SwitchField v-model="ban" :disabled="disabled" label="Ban attackers" description="Bans a client on all hosts after a clear attack: remote command execution, PHP or SQL injection, file inclusion or a Java attack that at least two rules match, Log4Shell, or a script for the Jenkins console that reads secrets. The first request still reaches the upstream. Leave it off if users post commands or code here, or exclude those paths." />
  <Notice v-if="ban && !disabled && scan && !scanIsOn" kind="warning">
    Nobody is banned yet, as Scan Protection is {{ scan.Settings.Enabled ? 'in preview' : 'off' }}. Change it under <RouterLink to="/scan-protection">Scan Protection</RouterLink>.
  </Notice>
</template>
