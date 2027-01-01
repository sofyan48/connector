<script setup lang="ts">
import type { Component } from 'vue'
import type { ButtonVariants } from '@/components/ui/button'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

/** A button with only an icon. The label is its tooltip and accessible name. */
defineOptions({ inheritAttrs: false })
withDefaults(defineProps<{
  icon: Component
  label: string
  variant?: ButtonVariants['variant']
  pending?: boolean
}>(), { variant: 'outline' })
</script>

<template>
  <Tooltip>
    <TooltipTrigger as-child>
      <Button
        type="button"
        :variant="variant"
        size="icon-sm"
        :aria-label="label"
        :disabled="pending"
        v-bind="$attrs"
      >
        <Spinner v-if="pending" />
        <component :is="icon" v-else />
      </Button>
    </TooltipTrigger>
    <TooltipContent>{{ label }}</TooltipContent>
  </Tooltip>
</template>
