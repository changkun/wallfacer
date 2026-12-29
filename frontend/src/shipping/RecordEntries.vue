<script setup lang="ts">
// What the record says about a change: who accepted it and what had looked at it, for each of its
// tasks where it has several.
import { computed } from 'vue';
import { entryLines, type Entry } from './record';

const props = defineProps<{ entries: Entry[] }>();
const all = computed(() => props.entries.map((entry) => ({ entry, lines: entryLines(entry) })).filter(({ lines }) => lines.length));
</script>

<template>
  <dl v-for="{ entry, lines } in all" :key="entry.task" class="record-entry">
    <template v-if="entries.length > 1"><dt>Task</dt><dd>{{ entry.title }}</dd></template>
    <template v-for="line in lines" :key="line.name + line.text">
      <dt>{{ line.name }}</dt>
      <dd>{{ line.text }}</dd>
    </template>
  </dl>
</template>

<style scoped>
.record-entry {
  display: grid;
  grid-template-columns: 76px minmax(0, 1fr);
  align-items: baseline;
  gap: 3px 10px;
  margin: 0;
}
.record-entry dt {
  color: var(--ink-3);
}
.record-entry dd {
  margin: 0;
  color: var(--ink-2);
  overflow-wrap: anywhere;
}
</style>
