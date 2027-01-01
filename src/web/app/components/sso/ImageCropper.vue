<script lang="ts">
export interface BrandingAsset { key: string, label: string, width: number, height: number }
</script>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, useTemplateRef, watch } from 'vue'
import { toast } from 'vue-sonner'
import ActionButton from '@/components/common/ActionButton.vue'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Label } from '@/components/ui/label'

/** Fit an image into the size of the login page image that it replaces */
const props = defineProps<{ asset: BrandingAsset, file: File, upload: (image: Blob) => Promise<boolean> }>()
const emit = defineEmits<{ close: [] }>()

const image = ref<ImageBitmap>()
const canvas = useTemplateRef('canvas')
// Offsets are in pixels of the final image
const view = reactive({ zoom: 100, x: 0, y: 0 })
const ratio = computed(() => `${props.asset.width} / ${props.asset.height}`)

function draw() {
  const source = image.value
  const context = canvas.value?.getContext('2d')
  if (!source || !context) return
  const { width, height } = props.asset
  const scale = Math.min(width / source.width, height / source.height) * view.zoom / 100
  const w = source.width * scale
  const h = source.height * scale
  context.clearRect(0, 0, width, height)
  context.imageSmoothingQuality = 'high'
  context.drawImage(source, (width - w) / 2 + view.x, (height - h) / 2 + view.y, w, h)
}
watch([image, canvas, view], draw, { flush: 'post' })

onMounted(async () => {
  try {
    image.value = await createImageBitmap(props.file)
  }
  catch {
    toast.error('The image could not be read')
    emit('close')
  }
})
onBeforeUnmount(() => image.value?.close())

function drag(event: PointerEvent) {
  if (!event.buttons) return
  const factor = props.asset.width / canvas.value!.clientWidth
  view.x += event.movementX * factor
  view.y += event.movementY * factor
}
function move(event: KeyboardEvent) {
  const [x, y] = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[event.key] ?? []
  if (x === undefined || y === undefined) return
  event.preventDefault()
  view.x += x * props.asset.width / 100
  view.y += y * props.asset.height / 100
}
async function apply() {
  const blob = await new Promise<Blob | null>(resolve => canvas.value!.toBlob(resolve, 'image/png'))
  if (!blob) return void toast.error('The image could not be created')
  if (await props.upload(blob)) emit('close')
}
</script>

<template>
  <Dialog open @update:open="emit('close')">
    <DialogContent class="max-h-[calc(100svh-2rem)] overflow-y-auto sm:max-w-lg">
      <DialogHeader>
        <DialogTitle>Position the image</DialogTitle>
        <DialogDescription>{{ asset.label }}, {{ asset.width }} × {{ asset.height }} pixels. Drag the image or use the arrow keys to move it.</DialogDescription>
      </DialogHeader>
      <canvas
        ref="canvas"
        :width="asset.width"
        :height="asset.height"
        tabindex="0"
        class="bg-muted focus-visible:ring-ring mx-auto max-h-80 max-w-full cursor-move touch-none rounded-lg border outline-none focus-visible:ring-2"
        :style="{ aspectRatio: ratio }"
        :aria-label="`Preview of ${asset.label}`"
        @pointerdown="event => canvas!.setPointerCapture(event.pointerId)"
        @pointermove="drag"
        @keydown="move"
      />
      <div class="flex items-center gap-3">
        <Label for="zoom">Zoom</Label>
        <input id="zoom" v-model.number="view.zoom" type="range" min="10" max="400" class="accent-primary min-w-0 flex-1">
        <span class="w-12 text-right text-sm tabular-nums">{{ view.zoom }}%</span>
      </div>
      <DialogFooter>
        <Button variant="outline" @click="Object.assign(view, { zoom: 100, x: 0, y: 0 })">Reset</Button>
        <Button variant="outline" @click="emit('close')">Cancel</Button>
        <ActionButton :disabled="!image" :action="apply">Upload</ActionButton>
      </DialogFooter>
    </DialogContent>
  </Dialog>
</template>
