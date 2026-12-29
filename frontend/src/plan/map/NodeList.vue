<script setup lang="ts">
// A list of nodes beside the graph, which is the other way to reach them.
import type { GraphNode } from '../../api/types';
import { stateOf } from './graph';

defineProps<{ title: string; /** What they are, for a tooltip. */ about?: string; items: { node: GraphNode; note: string }[]; selected: string | null }>();
const emit = defineEmits<{ select: [id: string] }>();
</script>

<template>
  <section class="card">
    <header class="nodes__head">
      <h2 :title="about">{{ title }} <span class="nodes__quiet">{{ items.length }}</span></h2>
    </header>
    <ul class="nodes">
      <li v-for="{ node, note } in items" :key="node.id">
        <button type="button" class="nodes__row" :aria-pressed="node.id === selected" @click="emit('select', node.id)">
          <span class="nodes__dot" :class="{ 'nodes__dot--task': node.kind === 'task' }" :style="{ background: stateOf(node.status).color }" />
          <span class="nodes__name" :title="node.label">{{ node.label }}</span>
          <span class="nodes__quiet">{{ note }}</span>
        </button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.nodes__head {
  padding: 10px 14px 6px;
}
.nodes__head > h2 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.nodes__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  font-weight: 400;
  color: var(--ink-3);
}
.nodes {
  margin: 0;
  padding: 0 6px 6px;
  list-style: none;
}
.nodes__row {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: 28px;
  padding: 3px 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  text-align: left;
  cursor: pointer;
}
.nodes__row:hover {
  background: var(--bg-hover);
}
.nodes__row[aria-pressed='true'] {
  background: var(--bg-active);
}
.nodes__row[aria-pressed='true'] > .nodes__quiet {
  color: var(--ink-2);
}
.nodes__dot {
  flex: none;
  width: 9px;
  height: 9px;
  border-radius: calc(var(--r-xs) / 3);
}
.nodes__dot--task {
  border-radius: 50%;
}
.nodes__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
