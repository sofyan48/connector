<script setup lang="ts">
import { useId } from 'vue'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Textarea } from '@/components/ui/textarea'

defineOptions({ inheritAttrs: false })
defineProps<{ label: string, description?: string, multiline?: boolean, disabled?: boolean }>()
const model = defineModel<string | number>()
const id = useId()
</script>

<template>
  <Field :data-disabled="disabled || undefined">
    <FieldLabel :for="id">{{ label }}</FieldLabel>
    <Textarea v-if="multiline" :id="id" v-model="model" :disabled="disabled" v-bind="$attrs" />
    <Input v-else :id="id" v-model="model" :disabled="disabled" v-bind="$attrs" />
    <FieldDescription v-if="description || $slots.default">
      <slot>{{ description }}</slot>
    </FieldDescription>
  </Field>
</template>
