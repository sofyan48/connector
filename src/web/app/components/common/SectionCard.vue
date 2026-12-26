<script setup lang="ts">
import { Card, CardAction, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from '@/components/ui/card'

defineProps<{ title: string, description?: string }>()
</script>

<template>
  <Card class="min-w-0">
    <CardHeader>
      <CardTitle>
        <h2>{{ title }}</h2>
      </CardTitle>
      <CardDescription v-if="description || $slots.description">
        <slot name="description">
          {{ description }}
        </slot>
      </CardDescription>
      <CardAction v-if="$slots.action">
        <slot name="action" />
      </CardAction>
    </CardHeader>
    <CardContent v-if="$slots.default" class="@container flex min-w-0 flex-col gap-5">
      <slot />
    </CardContent>
    <CardFooter v-if="$slots.footer" class="mt-auto flex-wrap gap-2.5">
      <slot name="footer" />
    </CardFooter>
  </Card>
</template>
