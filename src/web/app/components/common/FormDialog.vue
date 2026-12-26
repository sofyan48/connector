<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { FieldGroup } from '@/components/ui/field'
import { Spinner } from '@/components/ui/spinner'

/** A form in a dialog. It closes once `submit` returns true. */
const props = withDefaults(defineProps<{
  title: string
  description?: string
  /** Only for a dialog that does something else than save */
  action?: string
  submit: () => Promise<boolean>
  wide?: boolean
}>(), { action: 'Save' })
const open = defineModel<boolean>('open', { required: true })
const pending = ref(false)

async function onSubmit() {
  pending.value = true
  try {
    if (await props.submit()) open.value = false
  }
  finally {
    pending.value = false
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto" :class="wide ? 'sm:max-w-2xl' : 'sm:max-w-md'">
      <DialogHeader>
        <DialogTitle>{{ title }}</DialogTitle>
        <DialogDescription :class="{ 'sr-only': !description }">
          {{ description || title }}
        </DialogDescription>
      </DialogHeader>
      <form class="flex min-w-0 flex-col gap-5" @submit.prevent="onSubmit">
        <FieldGroup>
          <slot />
        </FieldGroup>
        <DialogFooter>
          <Button type="button" variant="outline" @click="open = false">Cancel</Button>
          <Button type="submit" :disabled="pending">
            <Spinner v-if="pending" data-icon="inline-start" />
            {{ action }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
