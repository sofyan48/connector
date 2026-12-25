<script setup lang="ts">
import { useId } from 'vue'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'

defineOptions({ inheritAttrs: false })
defineProps<{ label: string, description?: string }>()
const emit = defineEmits<{ select: [files: File[]] }>()
const id = useId()
</script>

<template>
  <Field>
    <FieldLabel :for="id">{{ label }}</FieldLabel>
    <Input :id="id" type="file" v-bind="$attrs" @change="(event: Event) => emit('select', [...(event.target as HTMLInputElement).files ?? []])" />
    <FieldDescription v-if="description">{{ description }}</FieldDescription>
  </Field>
</template>
