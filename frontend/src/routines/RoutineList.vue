<script setup lang="ts">
// The routines of the workspace. They are tasks of the server's stream, so the
// list follows what happens to them anywhere.
import { computed, ref, toRef } from 'vue';
import { api } from '../api/client';
import type { Flow, Task } from '../api/types';
import { instant } from '../lib/format';
import { useRulesStore } from '../rules/rules';
import { useTaskStore } from '../stores/tasks';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import RoutineDialog from './RoutineDialog.vue';
import RoutineRow from './RoutineRow.vue';

const tasks = useTaskStore();
/** Whose rule keeps them from running by themselves. */
const idleBy = computed(() => useRulesStore().against('autoimplement'));
const routines = computed(() => tasks.tasks.filter((t) => t.kind === 'routine').sort((a, b) => instant(a.created_at) - instant(b.created_at)));
const list = {
  data: computed({ get: () => (tasks.loaded ? routines.value : undefined), set: () => {} }),
  error: toRef(tasks, 'error'),
  loading: computed({ get: () => !tasks.loaded && !tasks.error, set: () => {} }),
  reload: tasks.refresh,
};

// Only their names are shown here, so a failure is not worth a message.
const fleets = useResource(() => api<Flow[] | null>('GET', '/api/flows'));
const DEFAULT = 'implement';
function fleetOf(routine: Task): string {
  const known = new Map((fleets.data.value ?? []).map((f) => [f.slug, f.name]));
  // The tasks of a routine whose fleet is gone go to the default one.
  return known.get(routine.routine_spawn_flow ?? DEFAULT) ?? known.get(DEFAULT) ?? '';
}

/** The routine that is edited, "new", or null while the dialog is closed. */
const open = ref<Task | 'new' | null>(null);
</script>

<template>
  <div>
    <div class="routines__head">
      <p>A routine makes a new task at a time of day or at an interval, for example an audit of the dependencies each Monday.</p>
      <button type="button" class="btn quiet" @click="open = 'new'"><AppIcon name="add" :size="13" /> New routine</button>
    </div>
    <p v-if="idleBy && routines.length" class="routines__idle">By a rule of {{ idleBy }} nothing starts without a person, so none of them runs by itself. You can still run one now.</p>
    <LoadState :of="list" failed="The routines could not be loaded." :is-empty="(all) => !all.length">
      <ul class="card routines">
        <RoutineRow v-for="routine in routines" :key="routine.id" :routine="routine" :fleet="fleetOf(routine)" @edit="open = routine" />
      </ul>
      <template #empty>
        <p class="routines__none">No routines yet.</p>
      </template>
    </LoadState>
    <RoutineDialog v-if="open" :routine="open === 'new' ? undefined : open" :fleet="open === 'new' ? undefined : fleetOf(open)" @close="open = null" />
  </div>
</template>

<style scoped>
.routines__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  margin-bottom: 10px;
}
.routines__head > p {
  margin: 0;
  color: var(--ink-3);
}
.routines__idle {
  margin: 0 0 10px;
  color: var(--warn-ink);
}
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
</style>
