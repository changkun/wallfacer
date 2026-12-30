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
  <AppMenu v-if="first" :items="items" label="Add agent" align="start" button-class="btn quiet lead" @select="emit('add', $event)"><AppIcon name="add" :size="14" /> Add agent</AppMenu>
  <AppMenu
    v-else :items="items" icon="add" :label="items.length ? t('Add agent') : t('All agents are in the workflow')" align="start" button-class="icon-btn sm" :disabled="!items.length"
    @select="emit('add', $event)"
  />
</template>
