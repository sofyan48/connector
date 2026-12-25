import { shallowRef } from 'vue'

export interface Question {
  title: string
  description?: string
  /** Name of the action, such as "Delete host" */
  action: string
  destructive?: boolean
}

export const question = shallowRef<Question & { answer: (yes: boolean) => void }>()

/** Ask the user to confirm something. ConfirmDialog in the layout shows the question. */
export function confirm(options: Question) {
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
