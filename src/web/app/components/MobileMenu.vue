<script setup lang="ts">
import { MenuIcon } from '@lucide/vue'
import { useMediaQuery } from '@vueuse/core'
import { ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import AppLogo from '@/components/AppLogo.vue'
import AppMenu from '@/components/AppMenu.vue'
import { Button } from '@/components/ui/button'
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle, SheetTrigger } from '@/components/ui/sheet'

/** The whole menu for small screens, where there is no room for the sidebar */
const open = ref(false)
const route = useRoute()
const hasSidebar = useMediaQuery('(min-width: 48rem)')
// Also for the back button, and when the window gets wide enough for the sidebar
watch([() => route.path, hasSidebar], () => open.value = false)
</script>

<template>
  <Sheet v-model:open="open">
    <SheetTrigger as-child>
      <Button variant="ghost" size="icon" aria-label="Menu"><MenuIcon class="size-5" /></Button>
    </SheetTrigger>
    <SheetContent side="left" class="ink gap-0 overflow-y-auto">
      <SheetHeader>
        <SheetTitle class="flex items-center gap-3 text-lg"><AppLogo class="size-8" /> Connector</SheetTitle>
        <SheetDescription class="sr-only">All pages</SheetDescription>
      </SheetHeader>
      <AppMenu class="px-3 pb-6" @select="open = false" />
    </SheetContent>
  </Sheet>
</template>
