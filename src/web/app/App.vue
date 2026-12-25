<script setup lang="ts">
import { Toaster } from '@/components/ui/sonner'
import { isDark } from '@/composables/useTheme'
</script>

<template>
  <RouterView />
  <Toaster :theme="isDark ? 'dark' : 'light'" />
</template>
