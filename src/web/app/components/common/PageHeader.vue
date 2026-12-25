<script setup lang="ts">
defineProps<{ title: string, description?: string }>()
</script>

<template>
  <div class="flex flex-wrap items-center gap-x-4 gap-y-3">
    <div class="flex min-w-0 flex-col gap-1">
      <div class="flex flex-wrap items-center gap-3">
        <h1 class="min-w-0 text-2xl font-semibold tracking-tight break-words">
          {{ title }}
        </h1>
        <slot name="badge" />
      </div>
      <p v-if="description" class="text-muted-foreground max-w-3xl text-sm">
        {{ description }}
      </p>
    </div>
    <div v-if="$slots.default" class="ml-auto flex flex-wrap items-center gap-2">
      <slot />
    </div>
  </div>
</template>
