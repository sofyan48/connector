<script setup lang="ts">
import { useResizeObserver } from '@vueuse/core'
import JsVectorMap from 'jsvectormap'
import { onBeforeUnmount, onMounted, useTemplateRef, watch } from 'vue'
import { countryName, formatCount } from '@/lib/format'
import 'jsvectormap/dist/jsvectormap.css'

const props = defineProps<{
  /** Visitors for each ISO country code, in any case */
  visitors: Record<string, number>
}>()

const container = useTemplateRef('container')
let map: JsVectorMap | undefined
let coloured: string[] = []

function visitorsOf(code: string) {
  return props.visitors[code] ?? props.visitors[code.toLowerCase()] ?? 0
}

// The colour scale of jsVectorMap has no gradient, so set the colours here
function paint() {
  if (!map) return
  for (const code of coloured) map.regions[code]?.element.setStyle('fill', 'var(--map-land)')

  const codes = Object.keys(props.visitors).map(code => code.toUpperCase()).filter(code => map?.regions[code])
  const highest = Math.max(1, ...codes.map(visitorsOf))
  for (const code of codes) {
    const strength = Math.round(30 + 70 * (visitorsOf(code) / highest))
    map.regions[code]?.element.setStyle('fill', `color-mix(in oklab, var(--chart-1) ${strength}%, var(--map-land))`)
  }
  coloured = codes
}

onMounted(async () => {
  // The map file registers itself on this global
  Object.assign(window, { jsVectorMap: JsVectorMap })
  await import('jsvectormap/dist/maps/world.js')
  if (!container.value) return

  map = new JsVectorMap({
    selector: container.value,
    map: 'world',
    zoomButtons: false,
    zoomOnScroll: false,
    regionsSelectable: false,
    backgroundColor: 'transparent',
    regionStyle: {
      initial: { fill: 'var(--map-land)', stroke: 'var(--card)', strokeWidth: 0.6 },
      hover: { fillOpacity: 0.8 },
    },
    onLoaded: () => setTimeout(paint),
    onRegionTooltipShow(_event: Event, tooltip: { text: (text: string) => void }, code: string) {
      const count = visitorsOf(code)
      tooltip.text(`${countryName(code)}: ${formatCount(count)} visitor${count === 1 ? '' : 's'}`)
    },
  })
})

watch(() => props.visitors, paint)
useResizeObserver(container, () => map?.updateSize())
onBeforeUnmount(() => {
  map?.destroy()
  map = undefined
})
</script>

<template>
  <div ref="container" class="h-72 w-full" role="img" aria-label="World map of visitors, the countries are listed next to it" />
</template>
