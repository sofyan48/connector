<script setup lang="ts">
import { ChevronDownIcon } from '@lucide/vue'
import { useStorage } from '@vueuse/core'
import { watch } from 'vue'
import NavIcon from '@/components/NavIcon.vue'
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from '@/components/ui/collapsible'
import { useNavigation } from '@/composables/useNavigation'
import { mainPages } from '@/lib/navigation'

/** The main pages, and all others in groups that open and close */
const emit = defineEmits<{ select: [] }>()
const { groups, activePath, activeGroup } = useNavigation()

const opened = useStorage<string[]>('connector_menu_open', [])
function setOpen(title: string, open: boolean) {
  opened.value = open ? [...new Set([...opened.value, title])] : opened.value.filter(other => other !== title)
}
// The current page is always in sight when it changes
watch(() => activeGroup.value?.title, title => title && setOpen(title, true), { immediate: true })
</script>

<template>
  <nav aria-label="Main" class="flex flex-col gap-1">
    <RouterLink
      v-for="item in mainPages"
      :key="item.to"
      :to="item.to"
      :aria-current="item.to === activePath ? 'page' : undefined"
      class="focus-visible:ring-ring flex h-10 shrink-0 items-center gap-3 rounded-lg px-3 text-sm outline-none focus-visible:ring-2 max-md:h-11"
      :class="item.to === activePath ? 'bg-card text-primary font-semibold' : 'hover:bg-card/60 font-medium'"
      @click="emit('select')"
    >
      <component :is="item.icon" class="size-4.75 shrink-0" :stroke-width="1.8" />
      {{ item.title }}
    </RouterLink>
    <Collapsible v-for="group in groups" :key="group.title" :open="opened.includes(group.title)" @update:open="open => setOpen(group.title, open)">
      <CollapsibleTrigger
        class="group/trigger focus-visible:ring-ring hover:bg-card/60 flex h-10 w-full items-center gap-3 rounded-lg px-3 text-left text-sm font-medium outline-none focus-visible:ring-2 max-md:h-11"
        :class="{ 'text-primary': group.title === activeGroup?.title }"
      >
        <component :is="group.icon" class="size-4.75 shrink-0" :stroke-width="1.8" />
        {{ group.title }}
        <ChevronDownIcon class="text-muted-foreground ml-auto size-4 -rotate-90 transition-transform group-data-[state=open]/trigger:rotate-0" />
      </CollapsibleTrigger>
      <CollapsibleContent>
        <ul class="ml-5.25 flex flex-col gap-0.5 border-l py-1 pl-2.5">
          <li v-for="item in group.items" :key="item.to">
            <RouterLink
              :to="item.to"
              :aria-current="item.to === activePath ? 'page' : undefined"
              class="focus-visible:ring-ring flex h-9 items-center gap-2.5 rounded-lg px-2.5 text-sm outline-none focus-visible:ring-2 max-md:h-11"
              :class="item.to === activePath ? 'bg-card text-primary font-semibold' : 'text-muted-foreground hover:bg-card/60 hover:text-foreground'"
              @click="emit('select')"
            >
              <NavIcon :item="item" />
              <span class="truncate">{{ item.title }}</span>
            </RouterLink>
          </li>
        </ul>
      </CollapsibleContent>
    </Collapsible>
  </nav>
</template>
