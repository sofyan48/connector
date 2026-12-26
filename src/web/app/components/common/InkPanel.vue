<script setup lang="ts">
/** A dark panel for the most important content of a page */
defineProps<{ title?: string, description?: string }>()
</script>

<template>
  <section class="ink @container flex min-w-0 flex-col gap-5 rounded-3xl p-5 text-sm sm:px-7 sm:py-6.5">
    <div v-if="title || $slots.action" class="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
      <div class="flex min-w-0 flex-[1_1_16rem] flex-col gap-1">
        <h2 class="text-[1.0625rem] leading-snug font-semibold tracking-tight">{{ title }}</h2>
        <p v-if="description" class="text-muted-foreground text-pretty">{{ description }}</p>
      </div>
      <slot name="action" />
    </div>
    <slot />
  </section>
</template>
