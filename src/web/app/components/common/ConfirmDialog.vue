<script setup lang="ts">
import { ref, watch } from 'vue'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import type { Question } from '@/stores/confirm'
import { useConfirmStore } from '@/stores/confirm'

const store = useConfirmStore()

// Keep the text while the dialog fades out
const shown = ref<Question>()
watch(() => store.question, value => value && (shown.value = value))
</script>

<template>
  <AlertDialog :open="!!store.question" @update:open="open => !open && store.question?.answer(false)">
    <AlertDialogContent>
      <AlertDialogHeader>
        <AlertDialogTitle>{{ shown?.title }}</AlertDialogTitle>
        <AlertDialogDescription>{{ shown?.description }}</AlertDialogDescription>
      </AlertDialogHeader>
      <AlertDialogFooter>
        <AlertDialogCancel>Cancel</AlertDialogCancel>
        <!-- AlertDialogAction closes the dialog before its click event, which would answer no -->
        <Button :variant="shown?.destructive ? 'destructive' : 'default'" @click="store.question?.answer(true)">
          {{ shown?.action }}
        </Button>
      </AlertDialogFooter>
    </AlertDialogContent>
  </AlertDialog>
</template>
