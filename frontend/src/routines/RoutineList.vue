<script setup lang="ts">
// The routines of the workspace. They are tasks of the server's stream, so the
// list follows what happens to them anywhere. They are in the order of their names, in which a
// row is found among many and none moves when a routine runs or is switched off.
import { computed, toRef } from 'vue';
import type { Task } from '../api/types';
import { instant } from '../lib/format';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import LoadState from '../ui/LoadState.vue';
import RoutineRow from './RoutineRow.vue';
import { useWorkflowOf } from './workflow';

const emit = defineEmits<{ open: [Task] }>();

const tasks = useTaskStore();
const routines = computed(() => tasks.tasks.filter((t) => t.kind === 'routine').sort((a, b) => taskName(a).localeCompare(taskName(b)) || instant(a.created_at) - instant(b.created_at)));
const list = {
  data: computed({ get: () => (tasks.loaded ? routines.value : undefined), set: () => {} }),
  error: toRef(tasks, 'error'),
  loading: computed({ get: () => !tasks.loaded && !tasks.error, set: () => {} }),
  reload: tasks.refresh,
};
const workflowOf = useWorkflowOf();
</script>

<template>
  <LoadState :of="list" failed="The routines could not be loaded." :is-empty="(all) => !all.length">
    <ul class="card routines">
      <RoutineRow v-for="routine in routines" :key="routine.id" :routine="routine" :workflow="workflowOf(routine)" @open="emit('open', routine)" />
    </ul>
    <template #empty>
      <p class="routines__none">No routines yet. A routine creates a task on a schedule, such as a dependency audit every Monday.</p>
    </template>
  </LoadState>
</template>

<style scoped>
.routines {
  overflow: hidden;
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
</style>
