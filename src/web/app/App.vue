<script setup lang="ts">
import { Toaster } from '@/components/ui/sonner'
import { useThemeStore } from '@/stores/theme'

const theme = useThemeStore()
</script>

<template>
  <RouterView />
  <Toaster :theme="theme.isDark ? 'dark' : 'light'" />
</template>
