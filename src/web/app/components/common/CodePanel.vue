<script setup lang="ts">
import { CopyIcon } from '@lucide/vue'
import InkPanel from '@/components/common/InkPanel.vue'
import { Button } from '@/components/ui/button'
import { copyText } from '@/lib/action'

/** Commands to copy. Lines that start with # are comments. */
defineProps<{ title: string, description?: string, code: string }>()
</script>

<template>
  <InkPanel :title="title" :description="description">
    <template #action>
      <Button variant="outline" size="sm" :aria-label="`Copy: ${title}`" @click="copyText(code)"><CopyIcon data-icon="inline-start" /> Copy</Button>
    </template>
    <!-- On one line, as white space is shown here -->
    <pre tabindex="0" class="focus-visible:ring-ring overflow-x-auto rounded-md font-mono text-[0.8125rem]/7 outline-none focus-visible:ring-2"><template v-for="(line, index) in code.split('\n')" :key="index"><span :class="{ 'text-muted-foreground': line.startsWith('#') }">{{ line }}</span>{{ '\n' }}</template></pre>
    <slot />
  </InkPanel>
</template>
