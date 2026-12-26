<script setup lang="ts">
defineProps<{ title: string, description?: string }>()
</script>

<template>
  <div class="flex flex-wrap items-end justify-between gap-x-6 gap-y-4">
    <div class="flex min-w-0 flex-[1_1_20rem] flex-col gap-1.5">
      <!-- The grey of a badge is the one of the page -->
      <div class="flex flex-wrap items-center gap-3 [&_[data-slot=badge][data-variant=secondary]]:bg-border">
        <h1 class="min-w-0 text-[1.625rem] leading-tight font-semibold tracking-[-0.03em] wrap-anywhere md:text-[2rem]">
          {{ title }}
        </h1>
        <slot name="badge" />
      </div>
      <p v-if="description" class="text-muted-foreground max-w-3xl text-[0.9375rem] text-pretty">
        {{ description }}
      </p>
    </div>
    <div v-if="$slots.default" class="flex flex-wrap items-center gap-2.5">
      <slot />
    </div>
  </div>
</template>
