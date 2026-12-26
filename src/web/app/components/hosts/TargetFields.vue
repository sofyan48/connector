<script setup lang="ts">
import { ref } from 'vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { checkTarget } from '@/lib/proxy'

/** The address of a server to proxy to. Leaving the address field detects its TLS settings. */
defineProps<{ label?: string, disabled?: boolean }>()
const address = defineModel<string>('address', { required: true })
const tls = defineModel<boolean>('tls', { required: true })
const skipVerify = defineModel<boolean>('skipVerify', { required: true })
const checking = ref(false)

async function detect() {
  if (!address.value.trim()) return
  checking.value = true
  const { target, tls: usesTls, selfSigned } = await checkTarget(address.value)
  address.value = target
  if (usesTls !== undefined) tls.value = usesTls
  if (selfSigned !== undefined) skipVerify.value = selfSigned
  checking.value = false
}
</script>

<template>
  <TextField v-model="address" :label="label ?? 'Target address'" placeholder="192.168.0.101:8000" class="font-mono" required :disabled="disabled" @change="detect">
    {{ checking ? 'Checking whether the target uses TLS...' : 'IP address or domain name with port, such as 192.168.0.101:8000 or example.com' }}
  </TextField>
  <SwitchField v-model="tls" label="Target uses TLS" description="The target only accepts HTTPS connections" :disabled="disabled" />
  <SwitchField v-if="tls" v-model="skipVerify" label="Ignore certificate errors" description="For targets with a self-signed or expired certificate" :disabled="disabled" />
</template>
