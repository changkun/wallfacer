<script setup lang="ts">
// Which parts of the work the map shows, and with what is over whether that is there from the
// archive too.
import { computed } from 'vue';
import type { Graph, Part } from './graph';
import { PARTS } from './parts';

const props = defineProps<{ graph: Graph }>();
const parts = defineModel<ReadonlySet<Part>>('parts', { required: true });
const archived = defineModel<boolean>('archived', { required: true });

const all = Object.entries(PARTS) as [Part, string][];
const counts = computed(() => new Map(all.map(([part]) => [part, props.graph.nodes.filter((n) => n.part === part).length])));
const toggle = (part: Part) => { parts.value = new Set(parts.value.has(part) ? [...parts.value].filter((p) => p !== part) : [...parts.value, part]); };
</script>

<template>
  <div class="parts" role="group" aria-label="Show">
    <label v-for="[part, label] in all" :key="part"><input type="checkbox" :checked="parts.has(part)" @change="toggle(part)"> {{ label }} <span v-if="counts.get(part)">{{ counts.get(part) }}</span></label>
    <label v-if="parts.has('done')"><input v-model="archived" type="checkbox"> Archived</label>
  </div>
</template>

<style scoped>
.parts {
  display: flex;
  flex-wrap: wrap;
  gap: 0 16px;
}
label {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: max(26px, var(--touch));
  cursor: pointer;
}
input {
  margin: 0;
}
span {
  color: var(--ink-3);
}
</style>
