<script setup lang="ts">
import { InfoIcon, TriangleAlertIcon } from '@lucide/vue'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'

defineProps<{ title?: string, kind?: 'info' | 'warning' | 'error' }>()
</script>

<template>
  <Alert :variant="kind === 'error' ? 'destructive' : 'default'" :class="{ '*:[svg]:text-warning': kind === 'warning' }">
    <InfoIcon v-if="!kind || kind === 'info'" />
    <TriangleAlertIcon v-else />
    <AlertTitle v-if="title">{{ title }}</AlertTitle>
    <AlertDescription><slot /></AlertDescription>
  </Alert>
</template>
