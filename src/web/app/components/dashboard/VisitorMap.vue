<script lang="ts">
import type { Country } from '@/lib/worldmap'
import { loadCountries } from '@/lib/worldmap'

// The map file only hands out its data once
let loaded: Promise<Country[]> | undefined
</script>

<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { countryName, formatCount } from '@/lib/format'

const props = defineProps<{
  /** Visitors for each ISO country code, in any case */
  visitors: Record<string, number>
}>()

const countries = shallowRef<Country[]>([])
onMounted(async () => {
  countries.value = await (loaded ??= loadCountries())
})

const counts = computed(() => new Map(Object.entries(props.visitors).map(([code, count]) => [code.toUpperCase(), count])))
const highest = computed(() => Math.max(1, ...counts.value.values()))
const land = computed(() => countries.value.filter(({ code }) => !counts.value.get(code)).map(({ dots }) => dots).join(''))
const visited = computed(() => countries.value.filter(({ code }) => counts.value.get(code)).map((country) => {
  const share = counts.value.get(country.code)! / highest.value
  return { ...country, strength: 45 + 55 * share, radius: 5 + 9 * Math.sqrt(share) }
}))

const hovered = ref<{ text: string, x: number, y: number }>()
function onMove(event: PointerEvent) {
  const code = (event.target as Element).getAttribute('data-code')
  const box = (event.currentTarget as Element).getBoundingClientRect()
  const count = code ? counts.value.get(code) ?? 0 : 0
  hovered.value = code ? { text: `${countryName(code)}: ${formatCount(count)} visitor${count === 1 ? '' : 's'}`, x: event.clientX - box.left, y: event.clientY - box.top } : undefined
}
</script>

<template>
  <div class="relative" @pointermove="onMove" @pointerleave="hovered = undefined">
    <svg viewBox="20 10 860 400" class="block h-auto w-full" role="img" aria-label="World map of visitors, the countries are listed next to it" fill="none" stroke-linecap="round">
      <path :d="land" stroke="var(--map-land)" stroke-width="5.2" />
      <path v-for="country in visited" :key="country.code" :d="country.dots" stroke-width="5.6" :stroke="`color-mix(in oklab, var(--chart-1) ${country.strength}%, var(--map-land))`" />
      <circle v-for="country in visited" :key="country.code" :cx="country.x" :cy="country.y" :r="country.radius" fill="var(--chart-1)" fill-opacity="0.22" />
      <path v-for="country in countries" :key="country.code" :d="country.path" :data-code="country.code" fill="transparent" />
    </svg>
    <span v-if="hovered" class="bg-ink pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-[calc(100%+10px)] rounded-md px-2.5 py-1.5 text-xs whitespace-nowrap text-white" :style="{ left: `${hovered.x}px`, top: `${hovered.y}px` }">{{ hovered.text }}</span>
  </div>
</template>
