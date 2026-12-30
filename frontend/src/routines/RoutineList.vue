<script setup lang="ts">
// The routines of the workspace. They are tasks of the server's stream, so the
// list follows what happens to them anywhere. They are in the order of their names, in which a
// row is found among many and none moves when a routine runs or is switched off.
import { computed, toRef } from 'vue';
import type { Task } from '../api/types';
import { t } from '../i18n';
import { instant } from '../lib/format';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import RoutineRow from './RoutineRow.vue';
import { useOwnWorkflow } from './workflow';

const emit = defineEmits<{ open: [Task]; /** A new one that begins with a text. */ make: [prompt: string] }>();

const EXAMPLES = [
  t('Review the repository for the three highest-impact improvements and create a task for each.'),
  t('Check the dependencies for known vulnerabilities and update those that are affected.'),
  t('Compare the documentation with the code and correct what does not match.'),
];

const tasks = useTaskStore();
const routines = computed(() => tasks.tasks.filter((task) => task.kind === 'routine').sort((a, b) => taskName(a).localeCompare(taskName(b)) || instant(a.created_at) - instant(b.created_at)));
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
    <ul class="list-rows">
      <RoutineRow v-for="routine in routines" :key="routine.id" :routine="routine" :workflow="workflowOf(routine)" @open="emit('open', routine)" />
    </ul>
    <template #empty>
      <p class="list-none">No routines yet. A routine creates a task on a schedule.</p>
      <section aria-label="Examples">
        <h2 class="routines__examples">Examples</h2>
        <ul class="list-rows">
          <li v-for="example in EXAMPLES" :key="example"><button type="button" class="list-row routines__example" @click="emit('make', example)"><AppIcon name="add" /> {{ example }}</button></li>
        </ul>
      </section>
    </template>
  </LoadState>
</template>

<style scoped>
.routines__examples {
  margin: 20px 0 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: var(--h-control);
}
.routines__example {
  align-items: flex-start;
  padding-block: 6px;
  line-height: 20px;
}
/* On the middle of the first line. */
.routines__example > svg {
  margin-top: 2px;
}
@media (max-width: 860px) {
  .routines__example {
    padding-block: 10px;
    line-height: 24px;
  }
  .routines__example > svg {
    margin-top: 4px;
  }
}
</style>
