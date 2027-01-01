<script setup lang="ts">
import { refDebounced, useEventListener } from '@vueuse/core'
import { computed, onMounted, ref, useTemplateRef } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import ActionButton from '@/components/common/ActionButton.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'
import { confirm } from '@/composables/useConfirm'
import { run } from '@/lib/action'
import { api } from '@/lib/api'
import { statusTexts } from '@/lib/stats'

/** Edit the HTML of an error page, with a preview */
const props = defineProps<{ name: string, content: string }>()
const emit = defineEmits<{ saved: [], close: [] }>()

const content = ref(props.content)
const saved = ref(props.content)
const dirty = computed(() => content.value !== saved.value)
const fileCode = /^([45]\d\d)\.html$/.exec(props.name)?.[1]
const code = ref<number | string>(Number(fileCode ?? 403))
const previewSource = refDebounced(content, 300)
const preview = computed(() => previewSource.value
  .replaceAll('{{status_code}}', String(code.value))
  .replaceAll('{{status_text}}', statusTexts[code.value] ?? 'Error'))

const root = useTemplateRef('root')
onMounted(() => root.value?.scrollIntoView({ block: 'start' }))

async function save() {
  const text = content.value
  if (await run(() => api.post('/api/errorpage/templates/save', { name: props.name, content: text }), 'Template saved')) {
    saved.value = text
    emit('saved')
  }
}
async function mayLeave() {
  return !dirty.value || confirm({ title: 'Discard the changes?', description: `${props.name} has changes that are not saved.`, action: 'Discard changes' })
}
defineExpose({ mayLeave })
onBeforeRouteLeave(mayLeave)
useEventListener(window, 'beforeunload', (event) => {
  if (dirty.value) event.preventDefault()
})
function onKeydown(event: KeyboardEvent) {
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 's') {
    event.preventDefault()
    save()
  }
}
</script>

<template>
  <div ref="root" class="scroll-mt-18">
    <SectionCard :title="`Edit ${name}`">
      <template #description>The status code and its text replace <code v-pre>{{status_code}}</code> and <code v-pre>{{status_text}}</code>.</template>
      <template #action><Badge v-if="dirty" variant="warning">Not saved</Badge></template>
      <div class="grid gap-5 *:min-w-0 xl:grid-cols-2">
        <Textarea v-model="content" aria-label="HTML" spellcheck="false" wrap="off" class="field-sizing-fixed h-[60svh] font-mono text-[0.8125rem]" @keydown="onKeydown" />
        <div class="flex flex-col gap-2">
          <div class="flex items-center gap-2"><Label for="preview-code">Preview as status code</Label><Input id="preview-code" v-model="code" type="number" min="400" max="599" class="w-24" /></div>
          <iframe :srcdoc="preview" title="Preview" sandbox="allow-scripts" referrerpolicy="no-referrer" class="min-h-80 w-full flex-1 rounded-xl border bg-white" />
        </div>
      </div>
      <template #footer>
        <ActionButton :disabled="!dirty" :action="save">Save</ActionButton>
        <Button variant="outline" @click="mayLeave().then(ok => ok && emit('close'))">Close</Button>
      </template>
    </SectionCard>
  </div>
</template>
