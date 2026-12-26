<script setup lang="ts">
import type { BadgeVariants } from '@/components/ui/badge'
import { Badge } from '@/components/ui/badge'

/** A badge with a dot for something that runs, or does not */
defineProps<{ variant?: BadgeVariants['variant'] }>()
</script>

<template>
  <Badge :variant="variant ?? 'secondary'"><span aria-hidden="true" class="size-1.75 rounded-full bg-current" /><slot /></Badge>
</template>
