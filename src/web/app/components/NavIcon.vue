<script setup lang="ts">
import type { NavItem } from '@/lib/navigation'

defineProps<{ item: NavItem }>()
</script>

<template>
  <img v-if="item.image" :src="item.image" alt="" class="size-4.5 shrink-0 rounded-sm">
  <component :is="item.icon" v-else class="size-4.5 shrink-0" />
</template>
