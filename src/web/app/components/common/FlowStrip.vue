<script setup lang="ts">
import type { Component } from 'vue'
import InkPanel from '@/components/common/InkPanel.vue'

/** The way of a request from one place to the next. The highlighted place is the one that the page is about. */
defineProps<{
  label?: string
  nodes: { icon: Component, title: string, note?: string, active?: boolean }[]
  /** Always draw it from top to bottom */
  vertical?: boolean
}>()
</script>

<template>
  <InkPanel>
    <p v-if="label" class="text-muted-foreground text-[0.8125rem]">{{ label }}</p>
    <ol class="flex flex-col" :class="{ '@2xl:flex-row @2xl:items-center': !vertical }">
      <li v-for="(node, index) in nodes" :key="index" class="flex min-w-0 flex-col" :class="{ '@2xl:flex-row @2xl:items-center': !vertical, '@2xl:flex-1': !vertical && index }">
        <span v-if="index" aria-hidden="true" class="bg-primary ml-6 h-6 w-0.5" :class="{ '@2xl:hidden': !vertical }" />
        <span v-if="index && !vertical" aria-hidden="true" class="text-primary mx-2.5 hidden min-w-8 flex-1 items-center @2xl:flex">
          <span class="size-2 shrink-0 rounded-full border-2 border-current" />
          <span class="flex-1 border-t-2 border-current" />
          <span class="size-2.5 shrink-0 rounded-full bg-current" />
        </span>
        <span class="flex min-w-0 items-center gap-3 rounded-xl border py-3 pr-4.5 pl-3.5" :class="[node.active ? 'bg-primary border-primary text-primary-foreground' : 'bg-card', { '@2xl:max-w-72': !vertical }]">
          <component :is="node.icon" class="size-5.5 shrink-0" :stroke-width="1.8" />
          <span class="flex min-w-0 flex-col">
            <span class="font-semibold">{{ node.title }}</span>
            <span v-if="node.note" class="font-mono text-xs wrap-anywhere" :class="{ 'text-muted-foreground': !node.active }">{{ node.note }}</span>
          </span>
        </span>
      </li>
    </ol>
    <slot />
  </InkPanel>
</template>
