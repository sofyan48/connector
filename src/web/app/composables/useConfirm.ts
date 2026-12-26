import type { Question } from '@/stores/confirm'
import { useConfirmStore } from '@/stores/confirm'

/** Ask the user to confirm something */
export const confirm = (options: Question) => useConfirmStore().ask(options)
