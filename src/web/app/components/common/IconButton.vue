<script setup lang="ts">
import type { Component } from 'vue'
import { Button } from '@/components/ui/button'
import { Spinner } from '@/components/ui/spinner'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

/** A button with only an icon. The label is its tooltip and accessible name. */
defineOptions({ inheritAttrs: false })
defineProps<{ icon: Component, label: string, destructive?: boolean, pending?: boolean }>()
</script>

<template>
  <Tooltip>
    <TooltipTrigger as-child>
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        :aria-label="label"
        :class="{ 'text-destructive hover:text-destructive': destructive }"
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
