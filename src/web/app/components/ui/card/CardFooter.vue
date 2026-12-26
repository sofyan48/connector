<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from 'cn'

const props = defineProps<{
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    data-slot="card-footer"
    :class="cn('px-5 sm:px-6 group-data-[size=sm]/card:px-4 flex items-center', props.class)"
  >
    <slot />
  </div>
</template>
