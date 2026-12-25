import { toast } from 'vue-sonner'
import { errorMessage } from './api'

/** Run something the user asked for and tell how it went. Returns false when it failed. */
export async function run(action: () => Promise<unknown>, success?: string) {
  try {
    await action()
    if (success) toast.success(success)
    return true
  }
  catch (e) {
    toast.error(errorMessage(e))
    return false
  }
}

export async function copyText(text: string) {
  await run(async () => {
    // The clipboard API only exists on HTTPS and localhost
    if (navigator.clipboard) return navigator.clipboard.writeText(text)
    const area = document.createElement('textarea')
    area.value = text
    // Inside an open dialog, as that keeps the focus to itself
    const parent = document.querySelector('[role=dialog]') ?? document.body
    parent.append(area)
    area.select()
    const copied = document.execCommand('copy')
    area.remove()
    if (!copied) throw new Error('The text could not be copied')
  }, 'Copied to clipboard')
}

/** Offer text as a file */
export function saveFile(name: string, content: string, type = 'text/plain') {
  const url = URL.createObjectURL(new Blob([content], { type }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
