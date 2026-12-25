<script setup lang="ts">
import { ref } from 'vue'
import SectionCard from '@/components/common/SectionCard.vue'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'

/** A card with a form, so Enter and the checks of the browser work */
const props = defineProps<{ title: string, description?: string, action: string, submit: () => Promise<unknown> }>()
const pending = ref(false)
async function onSubmit() {
  pending.value = true
  try {
    await props.submit()
  }
  finally {
    pending.value = false
  }
}
</script>

<template>
  <form class="min-w-0" @submit.prevent="onSubmit">
    <SectionCard :title="title" :description="description">
      <slot />
      <template #footer>
        <Button type="submit" :disabled="pending"><Spinner v-if="pending" data-icon="inline-start" /> {{ action }}</Button>
        <slot name="actions" />
      </template>
    </SectionCard>
  </form>
</template>
