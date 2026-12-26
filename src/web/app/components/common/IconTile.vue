<script lang="ts">
export type Tone = 'info' | 'success' | 'warning' | 'destructive' | 'violet' | 'muted'
</script>

<script setup lang="ts">
import type { Component } from 'vue'

withDefaults(defineProps<{ icon: Component, tone?: Tone, small?: boolean }>(), { tone: 'info' })
const tones: Record<Tone, string> = {
  info: 'bg-info-soft text-info',
  success: 'bg-success-soft text-success',
  warning: 'bg-warning-soft text-warning',
  destructive: 'bg-destructive-soft text-destructive',
  violet: 'bg-violet-soft text-violet',
  muted: 'bg-muted text-muted-foreground',
}
</script>

<template>
  <span aria-hidden="true" class="flex shrink-0 items-center justify-center" :class="[tones[tone], small ? 'size-9 rounded-lg' : 'size-11 rounded-xl']">
    <component :is="icon" :class="small ? 'size-4.5' : 'size-5.25'" />
  </span>
</template>
