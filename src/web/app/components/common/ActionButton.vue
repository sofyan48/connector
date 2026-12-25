<script setup lang="ts">
import { ref } from 'vue'
import type { ButtonVariants } from '@/components/ui/button'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

/** A button that shows a spinner until its action is done */
const props = defineProps<{
  action: () => unknown
  variant?: ButtonVariants['variant']
  size?: ButtonVariants['size']
  disabled?: boolean
}>()
const pending = ref(false)

async function onClick() {
  pending.value = true
  try {
    await props.action()
  }
  finally {
    pending.value = false
  }
}
</script>

<template>
  <Button type="button" :variant="variant" :size="size" :disabled="disabled || pending" @click="onClick">
    <Spinner v-if="pending" data-icon="inline-start" />
    <slot v-else name="icon" />
    <slot />
  </Button>
</template>
