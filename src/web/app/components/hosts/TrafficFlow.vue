<script setup lang="ts">
import { CloudIcon, MaximizeIcon, RefreshCwIcon, RotateCwSquareIcon, ScanIcon, ZoomInIcon, ZoomOutIcon } from '@lucide/vue'
import { useElementSize, useFullscreen, useStorage } from '@vueuse/core'
import { computed, reactive, ref, useTemplateRef, watch } from 'vue'
import IconButton from '@/components/common/IconButton.vue'
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { useResource } from '@/composables/useResource'
import { api } from '@/lib/api'
import { formatCount } from '@/lib/format'

/** Requests from the internet through the hosts to their upstream servers */
interface Upstream { origin: string, requireTLS: boolean, inactive: boolean, requestCount: number }
interface Proxy { domain: string, disabled: boolean, requestCount: number, upstreams: Upstream[] | null }
interface Node { key: string, x: number, y: number, title: string, note: string, count: string, off: boolean }

const { data, error, loading, reload } = useResource(async () => (await api.get<{ proxies: Proxy[] | null }>('/api/stats/trafficmap')).proxies ?? [])

// Vertical draws the internet at the top.
const orientation = useStorage('connector_trafficflow_layout', 'horizontal')
const vertical = computed(() => orientation.value === 'vertical')
const width = 190
const height = 56
const gap = 16
const radius = 44

const diagram = computed(() => {
  const proxies = [...data.value ?? []].sort((a, b) => b.requestCount - a.requestCount)
  // Hosts can share an upstream server
  const servers = new Map<string, Upstream>()
  for (const { upstreams } of proxies) {
    for (const upstream of upstreams ?? []) {
      const known = servers.get(upstream.origin)
      servers.set(upstream.origin, known
        ? { ...known, requestCount: Math.max(known.requestCount, upstream.requestCount), inactive: known.inactive && upstream.inactive }
        : upstream)
    }
  }
  const origins = [...servers.keys()]
  // `along` goes from the internet to the servers, `across` is the position in a row or column
  const [length, breadth] = vertical.value ? [height, width] : [width, height]
  const point = (along: number, across: number) => vertical.value ? { x: across, y: along } : { x: along, y: across }
  const span = (count: number) => Math.max(count * (breadth + gap) - gap, 0)
  const total = Math.max(span(proxies.length), span(origins.length), 100)
  const across = (index: number, count: number) => (total - span(count)) / 2 + index * (breadth + gap) + breadth / 2
  const hostStart = 2 * radius + 110
  const serverStart = hostStart + length + 110

  const edges: { key: string, path: string, width: number, color: string, flowing: boolean, duration: string }[] = []
  function connect(key: string, from: [number, number], to: [number, number], count: number, max: number, color: string) {
    const [a, b, c, d] = [point(...from), point((from[0] + to[0]) / 2, from[1]), point((from[0] + to[0]) / 2, to[1]), point(...to)]
    const share = count / Math.max(max, 1)
    edges.push({ key, path: `M${a.x} ${a.y}C${b.x} ${b.y} ${c.x} ${c.y} ${d.x} ${d.y}`, width: 2.5 + Math.sqrt(share) * 20, color, flowing: count > 0, duration: `${2.4 - share * 1.7}s` })
  }
  const maxHost = Math.max(...proxies.map(proxy => proxy.requestCount), 1)
  const maxServer = Math.max(...[...servers.values()].map(server => server.requestCount), 1)
  const node = (along: number, index: number, count: number) => point(along, across(index, count) - breadth / 2)

  const hosts: Node[] = proxies.map((proxy, index) => {
    const center = across(index, proxies.length)
    connect(`host:${proxy.domain}`, [2 * radius, total / 2], [hostStart, center], proxy.disabled ? 0 : proxy.requestCount, maxHost, 'var(--chart-1)')
    for (const upstream of proxy.upstreams ?? []) {
      const off = upstream.inactive || proxy.disabled
      connect(`${proxy.domain} ${upstream.origin}`, [hostStart + length, center], [serverStart, across(origins.indexOf(upstream.origin), origins.length)], off ? 0 : Math.min(proxy.requestCount, upstream.requestCount), maxServer, off ? 'var(--mark-off)' : 'var(--chart-1)')
    }
    const count = proxy.upstreams?.length ?? 0
    return { key: proxy.domain, ...node(hostStart, index, proxies.length), title: proxy.domain, note: proxy.disabled ? 'Disabled' : count ? `${count} upstream${count === 1 ? '' : 's'}` : 'No upstream', count: `${formatCount(proxy.requestCount)} requests`, off: proxy.disabled }
  })
  const upstreams: Node[] = [...servers.values()].map((server, index) => ({
    key: server.origin, ...node(serverStart, index, origins.length), title: server.origin, note: server.inactive ? 'Inactive' : server.requireTLS ? 'TLS' : '', count: `${formatCount(server.requestCount)} requests`, off: server.inactive,
  }))
  const size = point(serverStart + length, total)
  return { hosts, upstreams, edges, total: proxies.reduce((sum, proxy) => sum + proxy.requestCount, 0), internet: point(radius, total / 2), width: size.x, height: size.y }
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
  view.zoom = limit(Math.min((boxWidth.value - 32) / width, (boxHeight.value - 32) / height, 1))
  view.x = (boxWidth.value - width * view.zoom) / 2
  view.y = (boxHeight.value - height * view.zoom) / 2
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
      <CardDescription>From the internet to {{ data ? `${diagram.hosts.length} proxy host${diagram.hosts.length === 1 ? '' : 's'} and ${diagram.upstreams.length} upstream server${diagram.upstreams.length === 1 ? '' : 's'}` : 'your upstream servers' }}</CardDescription>
      <CardAction class="flex">
        <IconButton :icon="RefreshCwIcon" label="Refresh" :pending="loading" @click="reload" />
      </CardAction>
    </CardHeader>
    <CardContent class="flex-1">
      <div ref="root" class="bg-card relative h-full min-h-104">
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
          <p v-if="error || (data && !data.length)" class="p-4 text-sm" :class="error ? 'text-destructive' : 'text-muted-foreground'">{{ error || 'No host yet' }}</p>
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
                <text y="27" fill="#a3b8cb" class="text-[11px]">{{ formatCount(diagram.total) }} requests</text>
              </g>
              <g v-for="node in [...diagram.hosts.map(n => ({ ...n, server: false })), ...diagram.upstreams.map(n => ({ ...n, server: true }))]" :key="`${node.server} ${node.key}`" :transform="`translate(${node.x} ${node.y})`" :opacity="node.off ? 0.5 : 1">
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
