import { useStorage } from '@vueuse/core'
import { defineStore } from 'pinia'

/** What the user opened and closed in the menu. This browser remembers it. */
export const useLayoutStore = defineStore('layout', () => {
  /** Only the icons of the sidebar are left */
  const collapsed = useStorage('connector_sidebar_collapsed', false)
  /** Titles of the menu groups that are open */
  const openGroups = useStorage<string[]>('connector_menu_open', [])

  function setGroupOpen(title: string, open: boolean) {
    openGroups.value = open ? [...new Set([...openGroups.value, title])] : openGroups.value.filter(other => other !== title)
  }

  return { collapsed, openGroups, setGroupOpen }
})
