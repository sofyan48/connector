<script setup lang="ts">
import { useId } from 'vue'
import { Field, FieldContent, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Switch } from '@/components/ui/switch'

defineProps<{ label: string, description?: string, disabled?: boolean }>()
const model = defineModel<boolean>()
const id = useId()
</script>

<template>
  <Field orientation="horizontal" :data-disabled="disabled || undefined">
    <FieldContent>
      <FieldLabel :for="id">{{ label }}</FieldLabel>
      <FieldDescription v-if="description || $slots.default">
        <slot>{{ description }}</slot>
      </FieldDescription>
    </FieldContent>
    <Switch :id="id" v-model="model" :disabled="disabled" />
  </Field>
</template>
