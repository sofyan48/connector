<script setup lang="ts">
import { computed, onBeforeUnmount } from 'vue'
import { useRoute } from 'vue-router'
import { toast } from 'vue-sonner'
import Notice from '@/components/common/Notice.vue'
import PageHeader from '@/components/common/PageHeader.vue'
import { usePlugins } from '@/composables/usePlugins'

/** The page that a plugin provides */
const route = useRoute()
const { plugins } = usePlugins()
const id = computed(() => String(route.params.id))
const plugin = computed(() => plugins.value?.find(p => p.Spec.id === id.value))

// Plugin pages show messages with parent.msgbox(message, success, duration)
const host = window as { msgbox?: (message: string, success?: boolean, duration?: number) => void }
host.msgbox = (message, success = true, duration) => {
  toast[success ? 'success' : 'error'](String(message), { duration })
}
onBeforeUnmount(() => delete host.msgbox)
</script>

<template>
  <PageHeader :title="plugin?.Spec.name ?? 'Plugin'" :description="plugin?.Spec.description" />
  <Notice v-if="plugins !== undefined && !plugin?.Enabled" kind="warning">
    This plugin is not running. <RouterLink to="/plugins">Open Plugins</RouterLink>
  </Notice>
  <iframe v-else-if="plugin" :key="id" :src="`/plugin.ui/${encodeURIComponent(id)}/`" :title="plugin.Spec.name" sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-modals allow-downloads" class="min-h-[70svh] w-full flex-1 rounded-2xl border bg-white" />
</template>
