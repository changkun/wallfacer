<script setup lang="ts">
// All agents. A press opens one; while a fleet is edited, they can be dragged
// into it.
import { computed, ref } from 'vue';
import type { Agent } from '../api/types';
import { chosenModel, modelName } from '../models/models';
import { useConfigStore } from '../stores/config';
import AppIcon from '../ui/AppIcon.vue';

const props = defineProps<{ agents: Agent[]; draggable: boolean }>();
const emit = defineEmits<{ open: [slug: string]; add: [] }>();

const words = ref('');
const found = computed(() => {
  const text = words.value.trim().toLowerCase();
  return props.agents.filter((a) => [a.title, a.slug, a.description].some((part) => part?.toLowerCase().includes(text)));
});
const config = useConfigStore();
const about = (a: Agent) => modelName(config.server, chosenModel(config.server, a)) || (a.builtin ? 'Built in' : '');

function onDrag(e: DragEvent, slug: string) {
  e.dataTransfer?.setData('text/agent-slug', slug);
  if (e.dataTransfer) e.dataTransfer.effectAllowed = 'copy';
}
</script>

<template>
  <section class="card agents" aria-labelledby="agents-title">
    <header>
      <h2 id="agents-title">Agents</h2>
      <button type="button" class="btn quiet" @click="emit('add')"><AppIcon name="add" :size="12" /> New agent</button>
    </header>
    <div class="field-wrap agents__search">
      <AppIcon name="search" :size="14" />
      <input v-model="words" type="search" class="field" placeholder="Search agents" aria-label="Search agents" autocomplete="off" @keydown.escape.prevent="words = ''">
    </div>
    <ul>
      <li v-for="agent in found" :key="agent.slug" :draggable="draggable" @dragstart="onDrag($event, agent.slug)">
        <button type="button" :title="agent.description" @click="emit('open', agent.slug)">
          <span class="agents__name">{{ agent.title || agent.slug }}</span>
          <span class="agents__kind">{{ about(agent) }}</span>
          <span v-if="agent.description" class="agents__about">{{ agent.description }}</span>
        </button>
      </li>
    </ul>
    <p v-if="!found.length" class="agents__none">{{ words.trim() ? `No agent has “${words.trim()}” in its name or description.` : 'There are no agents.' }}</p>
  </section>
</template>

<style scoped>
.agents > header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 9px 10px 6px 14px;
}
.agents h2 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.agents__search {
  margin: 0 10px 6px;
}
.agents__search > .field {
  width: 100%;
}
.agents > ul {
  margin: 0;
  padding: 0 6px 6px;
  list-style: none;
}
.agents > ul button {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 1px 10px;
  width: 100%;
  padding: 7px 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
}
.agents > ul button:hover {
  background: var(--bg-hover);
}
.agents > ul > [draggable='true'] > button {
  cursor: grab;
}
.agents__name {
  overflow-wrap: anywhere;
}
.agents__kind,
.agents__about {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.agents__about {
  grid-column: 1 / -1;
  overflow: hidden;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agents__none {
  margin: 0;
  padding: 4px 14px 14px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
