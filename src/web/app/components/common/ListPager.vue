<script setup lang="ts">
import { computed } from 'vue'
import PageButtons from '@/components/common/PageButtons.vue'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

/** The controls below a list that the server sends page by page */
const props = defineProps<{
  total: number
  pages: number
  /** Also show them if all entries fit on one page */
  always?: boolean
}>()
const page = defineModel<number>('page', { required: true })
const size = defineModel<number>('size', { required: true })
const sizes = [20, 50, 100]

const range = computed(() => {
  const first = (page.value - 1) * size.value + 1
  return `${first}–${Math.min(first + size.value - 1, props.total)} of ${props.total}`
})
</script>

<template>
  <div v-if="total > (always ? 0 : sizes[0]!)" class="flex flex-wrap items-center justify-between gap-3 text-sm">
    <div class="flex items-center gap-3">
      <NativeSelect :model-value="String(size)" aria-label="Rows per page" @update:model-value="value => size = Number(value)">
        <NativeSelectOption v-for="option in sizes" :key="option" :value="String(option)">{{ option }} per page</NativeSelectOption>
      </NativeSelect>
      <span class="text-muted-foreground tabular-nums">{{ range }}</span>
    </div>
    <PageButtons v-model="page" :pages="pages" />
  </div>
</template>
