<script setup lang="ts">
import { useId } from 'vue'

/** One line of a card with settings: the name on the left, its control on the right */
defineProps<{ label: string, description?: string }>()
const id = useId()
</script>

<template>
  <div class="grid items-start gap-x-8 gap-y-2.5 py-5 *:min-w-0 @2xl:grid-cols-[13rem_minmax(0,1fr)]">
    <div class="flex flex-col gap-1 @2xl:pt-2.5">
      <label :for="id" class="leading-snug font-medium">{{ label }}</label>
      <p v-if="description" class="text-muted-foreground">{{ description }}</p>
    </div>
    <div class="flex flex-col gap-2">
      <slot :id="id" />
    </div>
  </div>
</template>
