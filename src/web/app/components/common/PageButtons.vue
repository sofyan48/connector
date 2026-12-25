<script setup lang="ts">
import { Button } from '@/components/ui/button'

defineProps<{ pages: number }>()
const page = defineModel<number>({ required: true })
</script>

<template>
  <div v-if="pages > 1" class="flex items-center justify-end gap-3 text-sm">
    <Button variant="outline" size="sm" :disabled="page <= 1" @click="page--">Previous</Button>
    <span class="tabular-nums">Page {{ page }} of {{ pages }}</span>
    <Button variant="outline" size="sm" :disabled="page >= pages" @click="page++">Next</Button>
  </div>
</template>
