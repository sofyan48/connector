import { defineStore } from 'pinia'
import { shallowRef } from 'vue'

export interface Question {
  title: string
  description?: string
  /** Name of the action, such as "Delete host" */
  action: string
  destructive?: boolean
}

/** The question that ConfirmDialog in the layout shows */
export const useConfirmStore = defineStore('confirm', () => {
  const question = shallowRef<Question & { answer: (yes: boolean) => void }>()

  function ask(options: Question) {
    question.value?.answer(false)
    return new Promise<boolean>((resolve) => {
      question.value = {
        destructive: true,
        ...options,
        answer(yes) {
          question.value = undefined
          resolve(yes)
        },
      }
    })
  }

  return { question, ask }
})
