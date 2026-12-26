<script setup lang="ts">
import NavIcon from '@/components/NavIcon.vue'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useNavigation } from '@/composables/useNavigation'
import { mainPages } from '@/lib/navigation'

/** The menu as icons only. The pages of a group open next to its icon. */
const { groups, activePath, activeGroup } = useNavigation()

const buttonClass = 'focus-visible:ring-ring flex size-11 shrink-0 items-center justify-center rounded-lg outline-none focus-visible:ring-2'
const stateClass = (active: boolean) => active ? 'bg-card text-primary' : 'text-muted-foreground hover:bg-card/60 hover:text-foreground data-[state=open]:bg-card/60 data-[state=open]:text-foreground'
</script>

<template>
  <nav aria-label="Main" class="flex flex-col items-center gap-1">
    <Tooltip v-for="item in mainPages" :key="item.to">
      <TooltipTrigger as-child>
        <RouterLink :to="item.to" :aria-label="item.title" :aria-current="item.to === activePath ? 'page' : undefined" :class="[buttonClass, stateClass(item.to === activePath)]">
          <component :is="item.icon" class="size-5" :stroke-width="1.8" />
        </RouterLink>
      </TooltipTrigger>
      <TooltipContent side="right">{{ item.title }}</TooltipContent>
    </Tooltip>
    <DropdownMenu v-for="group in groups" :key="group.title">
      <Tooltip>
        <TooltipTrigger as-child>
          <DropdownMenuTrigger as-child>
            <button type="button" :aria-label="group.title" :class="[buttonClass, stateClass(group.title === activeGroup?.title)]">
              <component :is="group.icon" class="size-5" :stroke-width="1.8" />
            </button>
          </DropdownMenuTrigger>
        </TooltipTrigger>
        <TooltipContent side="right">{{ group.title }}</TooltipContent>
      </Tooltip>
      <DropdownMenuContent side="right" align="start" :side-offset="10" class="ink w-56">
        <DropdownMenuGroup>
          <DropdownMenuLabel>{{ group.title }}</DropdownMenuLabel>
          <DropdownMenuItem v-for="item in group.items" :key="item.to" as-child>
            <RouterLink :to="item.to" :aria-current="item.to === activePath ? 'page' : undefined" class="aria-[current=page]:text-primary aria-[current=page]:font-semibold">
              <NavIcon :item="item" />
              <span class="truncate">{{ item.title }}</span>
            </RouterLink>
          </DropdownMenuItem>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  </nav>
</template>
