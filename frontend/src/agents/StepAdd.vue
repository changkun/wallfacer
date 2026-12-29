<script setup lang="ts">
// Puts an agent into a workflow, at its place in the list. The first one has words for it.
import { computed } from 'vue';
import type { Agent } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import { markOf } from './marks';

const props = defineProps<{ agents: Agent[]; first?: boolean }>();
const emit = defineEmits<{ add: [agent: string] }>();
const items = computed(() => props.agents.map((a) => ({ id: a.slug, label: a.title || a.slug, mark: markOf(a, a.title || a.slug), hint: a.description || undefined })));
</script>

<template>
  <AppMenu v-if="first" :items="items" label="Add agent" align="start" button-class="btn ghost" @select="emit('add', $event)"><AppIcon name="add" :size="14" /> Add agent</AppMenu>
  <AppMenu
    v-else :items="items" icon="add" :label="items.length ? 'Add agent' : 'All agents are in the workflow'" align="start" button-class="reach step-add" :disabled="!items.length"
    @select="emit('add', $event)"
  />
</template>

<style scoped>
/* Over the line from one agent to the next, which its ground hides. */
:deep(.step-add) {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 1px solid var(--rule-2);
  border-radius: 50%;
  background: var(--bg-card);
  color: var(--ink-3);
  cursor: pointer;
}
:deep(.step-add > svg) {
  width: 12px;
  height: 12px;
}
:deep(.step-add:hover:not(:disabled)),
:deep(.step-add.on:not(:disabled)) {
  border-color: var(--ink-3);
  color: var(--ink);
}
:deep(.step-add:disabled) {
  opacity: 0.5;
  cursor: default;
}
</style>
