<script setup lang="ts">
import { reactive, ref } from 'vue'
import { toast } from 'vue-sonner'
import ActionButton from '@/components/common/ActionButton.vue'
import Columns from '@/components/common/Columns.vue'
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import SwitchField from '@/components/common/SwitchField.vue'
import TextField from '@/components/common/TextField.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { confirm } from '@/composables/useConfirm'
import { useResource } from '@/composables/useResource'
import { run } from '@/lib/action'
import { api, withQuery } from '@/lib/api'
import type { BrandingAsset } from './ImageCropper.vue'
import ImageCropper from './ImageCropper.vue'

/** Texts and images of the Connector Auth login page */
const base = '/api/sso/zorxauth/customization'
const maxSize = 8 * 1024 * 1024
const form = reactive({ brandText: '', watermarkText: '', hideWatermarkText: false, hideWatermarkIcon: false })
const { data, error, reload } = useResource(async () => {
  const config = await api.get<typeof form & { assets: (BrandingAsset & { customized: boolean, description: string })[] }>(base)
  for (const key of Object.keys(form) as (keyof typeof form)[]) Object.assign(form, { [key]: config[key] })
  // The time makes the browser load changed images again
  return { assets: config.assets.map(asset => ({ ...asset, url: withQuery(`${base}/preview`, { asset: asset.key, t: Date.now() }) })) }
})
async function save() {
  if (await run(() => api.post(base, form), 'Login page updated')) await reload()
}

const input = ref<HTMLInputElement>()
const target = ref<BrandingAsset>()
const cropFile = ref<File>()
function pick(asset: BrandingAsset) {
  target.value = asset
  input.value!.value = ''
  input.value!.click()
}
async function onFile() {
  const file = input.value?.files?.[0]
  if (!file) return
  const extension = file.name.split('.').pop()!.toLowerCase()
  if (!['svg', 'png', 'jpg', 'jpeg', 'webp'].includes(extension)) return void toast.error('Use an SVG, PNG, JPG or WEBP image')
  if (file.size > maxSize) return void toast.error('The image is larger than 8 MB')
  if (extension === 'svg') await upload(file, file.name)
  else cropFile.value = file
}
async function upload(file: Blob, name: string) {
  const form = new FormData()
  form.append('asset', target.value!.key)
  form.append('file', file, name)
  const done = await run(() => api.upload(`${base}/upload`, form), 'Image updated')
  if (done) await reload()
  return done
}
async function reset(asset: string, label: string) {
  if (!await confirm({ title: `Restore ${label}?`, description: 'The uploaded files are deleted and the defaults are used again.', action: 'Restore default' })) return
  if (await run(() => api.post(`${base}/reset`, { asset }), 'Default restored')) await reload()
}
</script>

<template>
  <Notice v-if="error" kind="error">{{ error }}</Notice>
  <Columns>
    <SectionCard title="Text">
      <TextField v-model="form.brandText" label="Brand text" maxlength="48" placeholder="Connector Auth" description="In the top left corner. The default is used if empty." />
      <TextField v-model="form.watermarkText" label="Watermark text" maxlength="48" placeholder="Authentication Gateway" description="Under the watermark icon. The default is used if empty." />
      <SwitchField v-model="form.hideWatermarkText" label="Hide the watermark text" />
      <SwitchField v-model="form.hideWatermarkIcon" label="Hide the watermark icon" />
      <template #footer><ActionButton :disabled="!data" :action="save">Save</ActionButton></template>
    </SectionCard>

    <SectionCard title="Images" description="SVG, PNG, JPG or WEBP, up to 8 MB. Changes show at once on new visits of the login page.">
      <template #action><Button variant="destructive-soft" size="sm" @click="reset('all', 'all texts and images')">Restore all defaults</Button></template>
      <div v-for="asset in data?.assets" :key="asset.key" class="flex flex-wrap items-center gap-4">
        <div class="flex h-28 w-40 items-center justify-center overflow-hidden rounded-lg border p-2" :class="asset.key === 'watermark' || asset.key === 'wallpaper' ? 'bg-neutral-800' : 'bg-white'">
          <img :src="asset.url" alt="" class="max-h-full max-w-full object-contain">
        </div>
        <div class="flex min-w-0 flex-1 basis-60 flex-col gap-1 text-sm">
          <h3 class="flex items-center gap-2 font-medium">
            {{ asset.label }}
            <Badge :variant="asset.customized ? 'success' : 'secondary'">{{ asset.customized ? 'Customized' : 'Default' }}</Badge>
            <Badge v-if="asset.key === 'watermark' && form.hideWatermarkIcon" variant="outline">Hidden</Badge>
          </h3>
          <p class="text-muted-foreground">{{ asset.description }}</p>
          <p class="text-muted-foreground">Recommended size: {{ asset.width }} × {{ asset.height }} pixels</p>
          <div class="mt-1 flex gap-2">
            <Button variant="info" size="sm" @click="pick(asset)">Replace</Button>
            <Button v-if="asset.customized" variant="destructive-soft" size="sm" @click="reset(asset.key, asset.label)">Restore default</Button>
          </div>
        </div>
      </div>
      <input ref="input" type="file" class="hidden" accept=".svg,.png,.jpg,.jpeg,.webp" @change="onFile">
    </SectionCard>
  </Columns>
  <ImageCropper v-if="target && cropFile" :asset="target" :file="cropFile" :upload="blob => upload(blob, `${target!.key}.png`)" @close="cropFile = undefined" />
</template>
