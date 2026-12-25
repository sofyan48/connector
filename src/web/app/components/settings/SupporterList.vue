<script setup lang="ts">
import Notice from '@/components/common/Notice.vue'
import SectionCard from '@/components/common/SectionCard.vue'
import { Badge } from '@/components/ui/badge'
import { useResource } from '@/composables/useResource'
import { api } from '@/lib/api'

const { data: names, error } = useResource(async () => (await api.text('/script/supporters.txt')).split('\n').map(line => line.trim()).filter(line => line && !line.startsWith('#')))
</script>

<template>
  <SectionCard title="Financial supporters" description="Thank you to everyone who donated to keep Zoraxy free and open source!">
    <Notice v-if="error" kind="error">{{ error }}</Notice>
    <ul class="flex flex-wrap gap-2"><li v-for="(name, index) in names" :key="index"><Badge variant="secondary">{{ name }}</Badge></li></ul>
    <p class="text-muted-foreground text-xs">To hide or change your name, open a pull request in the <a class="underline" href="https://github.com/tobychui/zoraxy" target="_blank" rel="noopener noreferrer">Zoraxy repository</a> that edits <code>src/web/script/supporters.txt</code>.</p>
  </SectionCard>
</template>
