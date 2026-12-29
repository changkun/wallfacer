<script setup lang="ts">
// What the record says about each task of a change: who accepted it and what had looked at it.
import { computed } from 'vue';
import type { ShippingTask } from '../api/types.gen';
import { taskLink } from '../lib/links';
import { entryLines, type Entry } from './record';

const props = defineProps<{ entries: Entry[]; /** Those that can be opened here. */ tasks: ShippingTask[] }>();
const taskOf = (id: string) => props.tasks.find((t) => t.id.startsWith(id));
/** Those that git does not name, because the workspace records nothing. */
const others = computed(() => props.tasks.filter((t) => !props.entries.some((e) => t.id.startsWith(e.task))));
</script>

<template>
  <dl v-for="entry in entries" :key="entry.task" class="record-entry">
    <dt>Task</dt>
    <dd>
      <RouterLink v-if="taskOf(entry.task)" :to="taskLink(taskOf(entry.task)!.id)">{{ entry.title }}</RouterLink>
      <template v-else>{{ entry.title }}</template>
    </dd>
    <template v-for="line in entryLines(entry)" :key="line.name + line.text">
      <dt>{{ line.name }}</dt>
      <dd>{{ line.text }}</dd>
    </template>
  </dl>
  <dl v-for="task in others" :key="task.id" class="record-entry">
    <dt>Task</dt>
    <dd><RouterLink :to="taskLink(task.id)">{{ task.title }}</RouterLink></dd>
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
.record-entry a {
  display: inline-flex;
  align-items: center;
  min-height: var(--touch);
  color: var(--ink);
}
</style>
