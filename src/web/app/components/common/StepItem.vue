<script setup lang="ts">
/** A numbered step in a StepList, joined to the next one by a line */
defineProps<{ title: string }>()
</script>

<template>
  <li class="group/step flex gap-4 [counter-increment:step] sm:gap-4.5">
    <div aria-hidden="true" class="text-chart-1 flex shrink-0 flex-col items-center">
      <span class="text-info flex size-8.5 items-center justify-center rounded-full border-2 border-chart-1 text-sm font-semibold before:content-[counter(step)]" />
      <span class="w-0.5 flex-1 bg-current group-last/step:hidden" />
    </div>
    <div class="flex min-w-0 flex-1 flex-col items-start gap-2.5 pt-1.5 pb-7 group-last/step:pb-0">
      <h3 class="text-base font-semibold">{{ title }}</h3>
      <slot />
    </div>
  </li>
</template>
