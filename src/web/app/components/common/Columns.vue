<script setup lang="ts">
/**
 * Puts cards side by side, with the same height, when the content area is wide enough.
 * It looks at that area and not at the window, as the sidebar can be open or closed.
 */
defineProps<{
  /** The second column is a narrow one next to a table, so it needs more room */
  aside?: boolean
}>()
</script>

<template>
  <div class="@container">
    <div class="grid gap-4 *:min-w-0" :class="aside ? '@4xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]' : '@2xl:grid-cols-2'">
      <slot />
    </div>
  </div>
</template>
