<script setup lang="ts">
import { CloudIcon, MaximizeIcon, RefreshCwIcon, RotateCwSquareIcon, ScanIcon, ZoomInIcon, ZoomOutIcon } from '@lucide/vue'
import { useElementSize, useFullscreen, useStorage } from '@vueuse/core'
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'
import IconButton from '@/components/common/IconButton.vue'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { useResource } from '@/composables/useResource'
import { api } from '@/lib/api'
import { formatCount } from '@/lib/format'
import type { ProxyHost } from '@/lib/proxy'

/** Requests of today from the internet through one host to its upstream servers */
const props = defineProps<{ host: ProxyHost }>()
interface TrafficUpstream { origin: string, requireTLS: boolean, inactive: boolean, requestCount: number }
interface Traffic { domain: string, disabled: boolean, requestCount: number, upstreams: TrafficUpstream[] }
interface Node { key: string, x: number, y: number, title: string, note: string, count: string, off: boolean }

const { data, error, loading, reload } = useResource(() => api.get<Traffic>('/api/stats/trafficmap', { host: props.host.RootOrMatchingDomain }))
// The host is loaded again after each change, such as another upstream
watch(() => props.host, reload)

// Vertical draws the internet at the top.
const orientation = useStorage('connector_trafficflow_layout', 'horizontal')
const vertical = computed(() => orientation.value === 'vertical')
const width = 190
const height = 56
const gap = 16
const radius = 44

const diagram = computed(() => {
  const { domain = '', disabled = false, requestCount = 0, upstreams = [] } = data.value ?? {}
  // `along` goes from the internet to the servers, `across` is the position in a row or column
  const [length, breadth] = vertical.value ? [height, width] : [width, height]
  const point = (along: number, across: number) => vertical.value ? { x: across, y: along } : { x: along, y: across }
  const total = Math.max(upstreams.length * (breadth + gap) - gap, breadth, 2 * radius)
  const center = total / 2
  const start = (total - upstreams.length * (breadth + gap) + gap) / 2
  const hostStart = 2 * radius + 110
  const serverStart = hostStart + length + 110

  const max = Math.max(requestCount, ...upstreams.map(upstream => upstream.requestCount), 1)
  function connect(key: string, from: [number, number], to: [number, number], count: number, off: boolean) {
    const [a, b, c, d] = [point(...from), point((from[0] + to[0]) / 2, from[1]), point((from[0] + to[0]) / 2, to[1]), point(...to)]
    const share = off ? 0 : count / max
    return { key, path: `M${a.x} ${a.y}C${b.x} ${b.y} ${c.x} ${c.y} ${d.x} ${d.y}`, width: 2.5 + Math.sqrt(share) * 20, color: off ? 'var(--mark-off)' : 'var(--chart-1)', flowing: share > 0, duration: `${2.4 - share * 1.7}s` }
  }

  const edges = [connect('host', [2 * radius, center], [hostStart, center], requestCount, disabled)]
  const nodes: (Node & { server: boolean })[] = [{
    key: 'host', server: false, ...point(hostStart, center - breadth / 2), title: domain, off: disabled, count: `${formatCount(requestCount)} requests`,
    note: disabled ? 'Disabled' : upstreams.length ? `${upstreams.length} upstream${upstreams.length === 1 ? '' : 's'}` : 'No upstream',
  }]
  upstreams.forEach((upstream, index) => {
    const across = start + index * (breadth + gap)
    // The count of a shared upstream includes requests of other hosts
    edges.push(connect(upstream.origin, [hostStart + length, center], [serverStart, across + breadth / 2], Math.min(requestCount, upstream.requestCount), upstream.inactive || disabled))
    nodes.push({
      key: `upstream ${upstream.origin}`, server: true, ...point(serverStart, across), title: upstream.origin, off: upstream.inactive, count: `${formatCount(upstream.requestCount)} requests`,
      note: upstream.inactive ? 'Inactive' : upstream.requireTLS ? 'TLS' : '',
    })
  })
  const size = point(upstreams.length ? serverStart + length : hostStart + length, total)
  return { nodes, edges, requests: requestCount, internet: point(radius, center), width: size.x, height: size.y }
})

const root = useTemplateRef('root')
const canvas = useTemplateRef('canvas')
const { width: boxWidth, height: boxHeight } = useElementSize(canvas)
const { toggle: toggleFullscreen, isSupported: canFullscreen } = useFullscreen(root)
const view = reactive({ x: 0, y: 0, zoom: 1 })
const limit = (zoom: number) => Math.min(Math.max(zoom, 0.25), 3)
function fit() {
  const { width, height } = diagram.value
  if (!boxWidth.value || !width) return
  // Keep the diagram below the buttons
  const top = 64
  view.zoom = limit(Math.min((boxWidth.value - 32) / width, (boxHeight.value - top - 16) / height, 1))
  view.x = (boxWidth.value - width * view.zoom) / 2
  view.y = top + (boxHeight.value - top - 16 - height * view.zoom) / 2
}
// Follow the size of the card, until the user moves the diagram
const moved = ref(false)
watch([boxWidth, boxHeight, diagram], () => {
  if (!moved.value) fit()
})
watch(orientation, fit)
function reset() {
  moved.value = false
  fit()
}
/** Zoom around a point of the box, or its center */
function zoomBy(factor: number, x = boxWidth.value / 2, y = boxHeight.value / 2) {
  const zoom = limit(view.zoom * factor)
  view.x = x - (x - view.x) * zoom / view.zoom
  view.y = y - (y - view.y) * zoom / view.zoom
  view.zoom = zoom
  moved.value = true
}
function onWheel(event: WheelEvent) {
  // Without a modifier key, the wheel scrolls the page
  if (!event.ctrlKey && !event.metaKey) return
  event.preventDefault()
  const { left, top } = canvas.value!.getBoundingClientRect()
  zoomBy(Math.exp(-event.deltaY / 300), event.clientX - left, event.clientY - top)
}
function pan(x: number, y: number) {
  view.x += x
  view.y += y
  moved.value = true
}
function onDrag(event: PointerEvent) {
  if (event.buttons) pan(event.movementX, event.movementY)
}
function onKeydown(event: KeyboardEvent) {
  const direction = { ArrowLeft: [40, 0], ArrowRight: [-40, 0], ArrowUp: [0, 40], ArrowDown: [0, -40] }[event.key]
  if (!direction) return
  event.preventDefault()
  pan(direction[0]!, direction[1]!)
}
const shorten = (text: string, length: number) => text.length > length ? `${text.slice(0, length - 1)}…` : text
</script>

<template>
  <Card>
    <CardHeader>
      <CardTitle><h2>Traffic flow</h2></CardTitle>
      <CardDescription>Requests of this host today. An upstream that other hosts use too also counts their requests.</CardDescription>
      <CardAction class="flex">
        <IconButton :icon="RefreshCwIcon" label="Refresh" :pending="loading" @click="reload" />
      </CardAction>
    </CardHeader>
    <CardContent class="flex-1">
      <div ref="root" class="bg-card relative h-full min-h-80">
        <div
          ref="canvas"
          class="bg-field focus-visible:ring-ring absolute inset-0 cursor-grab touch-pan-y overflow-hidden rounded-xl border outline-none select-none focus-visible:ring-2 active:cursor-grabbing"
          tabindex="0"
          role="group"
          aria-label="Traffic diagram. Move it with the arrow keys."
          @wheel="onWheel"
          @pointerdown="event => canvas!.setPointerCapture(event.pointerId)"
          @pointermove="onDrag"
          @keydown="onKeydown"
        >
          <p v-if="error" class="text-destructive p-4 text-sm">{{ error }}</p>
          <svg v-else-if="data" class="size-full">
            <g :transform="`translate(${view.x} ${view.y}) scale(${view.zoom})`">
              <g v-for="edge in diagram.edges" :key="edge.key" fill="none" :stroke="edge.color">
                <path :d="edge.path" :stroke-width="edge.width" opacity="0.38" />
                <path v-if="edge.flowing" :d="edge.path" :stroke-width="2" class="flow" :style="{ animationDuration: edge.duration }" />
              </g>
              <g :transform="`translate(${diagram.internet.x} ${diagram.internet.y})`" text-anchor="middle">
                <rect x="-44" y="-44" width="88" height="88" rx="16" fill="var(--ink)" />
                <CloudIcon x="-12" y="-32" width="24" height="24" color="#74bbf9" />
                <text y="9" fill="#eaf2f9" class="text-[13px] font-semibold">Internet</text>
                <text y="27" fill="#a3b8cb" class="text-[11px]">{{ formatCount(diagram.requests) }} requests</text>
              </g>
              <g v-for="node in diagram.nodes" :key="node.key" :transform="`translate(${node.x} ${node.y})`" :opacity="node.off ? 0.5 : 1">
                <title>{{ node.title }}</title>
                <rect width="190" height="56" rx="10" fill="var(--card)" stroke="var(--border)" />
                <text x="12" y="23" fill="var(--foreground)" class="text-[12.5px]" :class="node.server ? 'font-mono' : 'font-semibold'">{{ shorten(node.title, node.server ? 22 : 26) }}</text>
                <text x="12" y="42" fill="var(--muted-foreground)" class="text-[11px]">{{ node.count }}</text>
                <text x="178" y="42" text-anchor="end" fill="var(--muted-foreground)" class="text-[11px]">{{ node.note }}</text>
              </g>
            </g>
          </svg>
        </div>
        <div class="bg-card absolute top-3 right-3 flex gap-1 rounded-xl border p-1">
          <IconButton :icon="ZoomOutIcon" label="Zoom out" @click="zoomBy(1 / 1.2)" />
          <IconButton :icon="ZoomInIcon" label="Zoom in" @click="zoomBy(1.2)" />
          <IconButton :icon="ScanIcon" label="Fit the diagram" @click="reset" />
          <IconButton :icon="RotateCwSquareIcon" :label="vertical ? 'Horizontal layout' : 'Vertical layout'" @click="orientation = vertical ? 'horizontal' : 'vertical'" />
          <IconButton v-if="canFullscreen" :icon="MaximizeIcon" label="Full screen" @click="toggleFullscreen" />
        </div>
      </div>
    </CardContent>
  </Card>
</template>

<style scoped>
.flow {
  stroke-dasharray: 4 16;
  stroke-linecap: round;
  opacity: 0.55;
  animation: flow linear infinite;
}
@keyframes flow {
  to { stroke-dashoffset: -40; }
}
@media (prefers-reduced-motion: reduce) {
  .flow { animation: none; }
}
</style>
