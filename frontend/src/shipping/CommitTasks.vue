<script setup lang="ts">
// The tasks that a commit is the work of. One that is not here any more, or that the person
// cannot open, has its name alone.
import { computed } from 'vue';
import type { ShippingTask } from '../api/types.gen';
import { taskLink } from '../lib/links';
import AppIcon from '../ui/AppIcon.vue';
import type { Entry } from './record';

const props = defineProps<{ entries: Entry[]; /** Those that can be opened here. */ tasks: ShippingTask[] }>();
const gone = computed(() => props.entries.filter((e) => !props.tasks.some((t) => t.id.startsWith(e.task))));
</script>

<template>
  <ul class="commit-tasks" :aria-label="tasks.length + gone.length > 1 ? 'Tasks' : 'Task'">
    <li v-for="task in tasks" :key="task.id"><AppIcon name="board" :size="14" /><RouterLink :to="taskLink(task.id)">{{ task.title }}</RouterLink></li>
    <li v-for="entry in gone" :key="entry.task"><AppIcon name="board" :size="14" /><span>{{ entry.title }}</span></li>
  </ul>
</template>

<style scoped>
.commit-tasks {
  display: grid;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--fs-base);
}
.commit-tasks > li {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(28px, var(--touch));
  color: var(--ink-3);
}
.commit-tasks > li > svg {
  flex: none;
}
.commit-tasks > li > * {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.commit-tasks a {
  color: var(--ink);
  line-height: max(28px, var(--touch));
}
</style>
