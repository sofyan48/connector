<script setup lang="ts">
import { SearchIcon } from '@lucide/vue'
import { InputGroup, InputGroupAddon, InputGroupInput } from '@/components/ui/input-group'

defineProps<{ placeholder: string }>()
const model = defineModel<string>({ required: true })
</script>

<template>
  <InputGroup class="w-full sm:w-64">
    <InputGroupAddon><SearchIcon /></InputGroupAddon>
    <InputGroupInput v-model="model" type="search" :placeholder="placeholder" :aria-label="placeholder" @keydown.esc="model = ''" />
  </InputGroup>
</template>
