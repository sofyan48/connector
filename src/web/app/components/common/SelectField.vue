<script setup lang="ts" generic="T extends string | number">
import { useId } from 'vue'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

defineProps<{
  label: string
  options: { value: T, label: string }[]
  description?: string
  disabled?: boolean
}>()
const model = defineModel<T>()
const id = useId()
</script>

<template>
  <Field :data-disabled="disabled || undefined">
    <FieldLabel :for="id">{{ label }}</FieldLabel>
    <NativeSelect :id="id" v-model="model" class="w-full" :disabled="disabled">
      <NativeSelectOption v-for="option in options" :key="option.value" :value="option.value">
        {{ option.label }}
      </NativeSelectOption>
    </NativeSelect>
    <FieldDescription v-if="description || $slots.default">
      <slot>{{ description }}</slot>
    </FieldDescription>
  </Field>
</template>
