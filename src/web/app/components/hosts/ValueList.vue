<script setup lang="ts">
import { XIcon } from '@lucide/vue'
import { ref, useId } from 'vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Field, FieldDescription, FieldLabel } from '@/components/ui/field'
import { Input } from '@/components/ui/input'
import { Spinner } from '@/components/ui/spinner'

/** A list of short texts that is saved after each change */
const props = defineProps<{
  label: string
  values: string[]
  placeholder?: string
  description?: string
  suggestions?: string[]
  /** Shows each value in its own colour */
  hues?: Record<string, number>
  /** Read more than one value from the input */
  parse?: (text: string) => string[]
  save: (values: string[]) => Promise<boolean>
}>()
const id = useId()
const input = ref('')
const pending = ref(false)

async function change(values: string[]) {
  pending.value = true
  const done = await props.save(values)
  pending.value = false
  return done
}

async function add() {
  const text = input.value.trim()
  const added = (props.parse ? props.parse(text) : [text]).filter(value => value && !props.values.includes(value))
  if (added.length && !await change([...props.values, ...added])) return
  input.value = ''
}
</script>

<template>
  <Field>
    <FieldLabel :for="id">{{ label }}</FieldLabel>
    <div v-if="values.length" class="flex flex-wrap gap-2">
      <Badge v-for="value in values" :key="value" :variant="hues ? 'tag' : 'secondary'" class="h-6 pr-1" :style="hues && { '--tag-hue': hues[value] }">
        {{ value }}
        <button type="button" class="hover:bg-foreground/10 rounded-full p-0.5" :aria-label="`Remove ${value}`" :disabled="pending" @click="change(values.filter(v => v !== value))">
          <XIcon class="size-3" />
        </button>
      </Badge>
    </div>
    <div class="flex gap-2">
      <Input :id="id" v-model="input" :placeholder="placeholder" :list="suggestions ? `${id}-list` : undefined" @keydown.enter.prevent="add" />
      <datalist v-if="suggestions" :id="`${id}-list`">
        <option v-for="value in suggestions.filter(s => !values.includes(s))" :key="value" :value="value" />
      </datalist>
      <Button type="button" variant="outline" :disabled="pending || !input.trim()" @click="add">
        <Spinner v-if="pending" data-icon="inline-start" /> Add
      </Button>
    </div>
    <FieldDescription v-if="description">{{ description }}</FieldDescription>
  </Field>
</template>
