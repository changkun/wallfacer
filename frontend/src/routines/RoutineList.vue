<script setup lang="ts">
// The routines of the workspace. They are tasks of the server's stream, so the
// list follows what happens to them anywhere. They are in the order of their names, in which a
// row is found among many and none moves when a routine runs or is switched off.
import { computed, toRef } from 'vue';
import type { Task } from '../api/types';
import { instant } from '../lib/format';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import RoutineRow from './RoutineRow.vue';
import { useOwnWorkflow } from './workflow';

const emit = defineEmits<{ open: [Task]; /** A new one that begins with a text. */ make: [prompt: string] }>();

const EXAMPLES = [
  'Review the repository for the three highest-impact improvements and create a task for each.',
  'Check the dependencies for known vulnerabilities and update those that are affected.',
  'Compare the documentation with the code and correct what does not match.',
];

const tasks = useTaskStore();
const routines = computed(() => tasks.tasks.filter((t) => t.kind === 'routine').sort((a, b) => taskName(a).localeCompare(taskName(b)) || instant(a.created_at) - instant(b.created_at)));
const list = {
  data: computed({ get: () => (tasks.loaded ? routines.value : undefined), set: () => {} }),
  error: toRef(tasks, 'error'),
  loading: computed({ get: () => !tasks.loaded && !tasks.error, set: () => {} }),
  reload: tasks.refresh,
};
const workflowOf = useOwnWorkflow();
</script>

<template>
  <LoadState :of="list" failed="The routines could not be loaded." :is-empty="(all) => !all.length">
    <ul class="card rows routines">
      <RoutineRow v-for="routine in routines" :key="routine.id" :routine="routine" :workflow="workflowOf(routine)" @open="emit('open', routine)" />
    </ul>
    <template #empty>
      <p class="routines__none">No routines yet. A routine creates a task on a schedule.</p>
      <section aria-label="Examples">
        <h2 class="eyebrow routines__examples">Examples</h2>
        <ul class="card rows routines">
          <li v-for="example in EXAMPLES" :key="example"><button type="button" class="row clickable routines__example" @click="emit('make', example)"><AppIcon name="add" :size="14" /> {{ example }}</button></li>
        </ul>
      </section>
    </template>
  </LoadState>
</template>

<style scoped>
.routines {
  margin: 0;
  padding: 0;
  list-style: none;
}
.routines__none {
  margin: 0;
  padding: 14px 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
.routines__examples {
  margin: 8px 0 6px;
}
.routines__example {
  align-items: flex-start;
  width: 100%;
  padding-block: 10px;
  line-height: 1.4;
  text-align: left;
}
/* On the middle of the first line. */
.routines__example > svg {
  flex: none;
  margin-top: calc(0.7em - 7px);
  color: var(--ink-3);
}
.routines > li:first-child > .routines__example {
  border-top: none;
}
</style>
