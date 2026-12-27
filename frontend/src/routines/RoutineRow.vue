<script setup lang="ts">
// A routine in the list: what it is called, when it runs, and its controls.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useRulesStore } from '../rules/rules';
import { TASK_ACTIONS, useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import RoutineInterval from './RoutineInterval.vue';
import { lastRun, nextRun, timesText, useRoutineActions } from './schedule';

const props = defineProps<{ routine: Task; fleet: string }>();
const emit = defineEmits<{ edit: [] }>();

const now = useNow();
const rules = useRulesStore();
const schedule = useRoutineActions();
const task = useTaskActions();
const name = computed(() => taskName(props.routine));
const busy = computed(() => schedule.busy(props.routine) || task.busy(props.routine));
</script>

<template>
  <li class="routine">
    <div class="routine__what">
      <button type="button" class="routine__name" :title="routine.prompt" @click="emit('edit')">{{ name }}</button>
      <p class="routine__facts">
        <span v-if="routine.routine_daily">{{ timesText(routine) }}</span>
        <span :title="dateTime(routine.routine_next_run, now)">{{ nextRun(routine, now, rules.against('autoimplement')) }}</span>
        <span :title="dateTime(routine.routine_last_fired_at, now)">{{ lastRun(routine, now) }}</span>
        <span>{{ fleet }}</span>
      </p>
    </div>
    <div class="routine__controls">
      <RoutineInterval v-if="!routine.routine_daily" :routine="routine" :label="`How often “${name}” runs`" :disabled="busy" @change="schedule.schedule(routine, $event)" />
      <AppSwitch :on="!!routine.routine_enabled" :label="`Runs “${name}” on schedule`" hide-label :busy="busy" @change="schedule.schedule(routine, { enabled: $event })" />
      <button type="button" class="btn quiet" title="Make a task of it now" :disabled="busy" @click="schedule.runNow(routine)">Run now</button>
      <button type="button" class="icon-btn sm" title="Edit" :aria-label="`Edit “${name}”`" @click="emit('edit')"><AppIcon name="edit" :size="14" /></button>
      <button type="button" class="icon-btn sm danger" :title="TASK_ACTIONS.delete.title" :aria-label="`Delete “${name}”`" :disabled="busy" @click="task.run(routine, 'delete')">
        <AppIcon name="trash" :size="14" />
      </button>
    </div>
  </li>
</template>

<style scoped>
.routine {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 16px;
  padding: 11px 14px;
}
.routine + .routine {
  border-top: 1px solid var(--rule);
}
.routine__what {
  flex: 1 1 260px;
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
.routine__name:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.routine__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 0 12px;
  margin: 2px 0 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.routine__controls {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
}
</style>
