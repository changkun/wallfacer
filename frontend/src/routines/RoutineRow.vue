<script setup lang="ts">
// A routine in the list: what it is called, when it runs, and whether it does. A press
// anywhere else on the row opens it.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useProjectsStore } from '../projects/projects';
import { useRulesStore } from '../rules/rules';
import { TASK_ACTIONS, useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import { besideControls } from '../ui/besideControls';
import { lastRun, nextRun, timesText, useRoutineActions } from './schedule';

const props = defineProps<{ routine: Task; workflow: string }>();
const emit = defineEmits<{ open: [] }>();

const now = useNow();
const rules = useRulesStore();
const projects = useProjectsStore();
const schedule = useRoutineActions();
const task = useTaskActions();
const name = computed(() => taskName(props.routine));
const busy = computed(() => schedule.busy(props.routine) || task.busy(props.routine));

const press = besideControls(() => emit('open'));
const MENU = [
  { id: 'run', label: 'Run now', hint: 'Make a task of it now', icon: 'play' },
  { id: 'delete', label: TASK_ACTIONS.delete.label, icon: TASK_ACTIONS.delete.icon, danger: true, separated: true },
] as const;
const choose = (id: typeof MENU[number]['id']) => (id === 'run' ? schedule.runNow(props.routine) : task.run(props.routine, 'delete'));
</script>

<template>
  <li class="routine" @click="press">
    <div class="routine__what">
      <button type="button" class="routine__name" :title="routine.prompt" @click="emit('open')">{{ name }}</button>
      <p class="routine__facts">
        <span>{{ timesText(routine) }}</span>
        <span :title="dateTime(routine.routine_next_run, now)">{{ nextRun(routine, now, rules.against('autoimplement')) }}</span>
        <span :title="dateTime(routine.routine_last_fired_at, now)">{{ lastRun(routine, now) }}</span>
        <span>{{ workflow }}</span>
        <span v-if="projects.nameOf(routine.project)">{{ projects.nameOf(routine.project) }}</span>
      </p>
    </div>
    <AppSwitch :on="!!routine.routine_enabled" :label="`Runs “${name}” on schedule`" hide-label :busy="busy" @change="schedule.schedule(routine, { enabled: $event })" />
    <AppMenu :items="[...MENU]" :label="`More for “${name}”`" button-class="icon-btn sm" :disabled="busy" @select="choose" />
  </li>
</template>

<style scoped>
.routine {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 11px 14px;
  cursor: pointer;
}
.routine:hover {
  background: var(--bg-hover);
}
.routine + .routine {
  border-top: 1px solid var(--rule);
}
.routine__what {
  flex: 1;
  min-width: 0;
}
.routine__name {
  display: block;
  max-width: 100%;
  overflow: hidden;
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
  text-align: left;
  text-overflow: ellipsis;
  white-space: nowrap;
  cursor: pointer;
}
.routine__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 0 12px;
  margin: 2px 0 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
