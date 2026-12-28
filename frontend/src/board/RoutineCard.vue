<script setup lang="ts">
// A routine on the board: when it runs, and the controls of its schedule. Each
// run is a task of its own, on a card of its own.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import { dateTime } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useProjectsStore } from '../projects/projects';
import RoutineInterval from '../routines/RoutineInterval.vue';
import { lastRun, nextRun, timesText, useRoutineActions } from '../routines/schedule';
import { useRulesStore } from '../rules/rules';
import { TASK_ACTIONS, useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import MarkedText from '../ui/MarkedText.vue';
import { useBoardStore } from './board';
import { moveFocus } from './cardFocus';

const props = defineProps<{ task: Task }>();

const board = useBoardStore();
const actions = useTaskActions();
const routine = useRoutineActions();
const now = useNow();
const rules = useRulesStore();
const projects = useProjectsStore();

const name = computed(() => taskName(props.task));
const next = computed(() => nextRun(props.task, now.value, rules.against('autoimplement')));
const last = computed(() => lastRun(props.task, now.value));
const project = computed(() => projects.nameBeside(props.task.project));
const menu = [{ id: 'delete' as const, label: TASK_ACTIONS.delete.label, icon: TASK_ACTIONS.delete.icon, danger: true }];

function onKeydown(e: KeyboardEvent) {
  const link = e.target as HTMLElement;
  if (!link.matches('[data-card-link]')) return;
  if (e.key === ' ') link.click();
  else if (e.metaKey || e.ctrlKey || e.altKey || !moveFocus(link, e.key)) return;
  e.preventDefault();
}
</script>

<template>
  <article class="task-card" :data-task="task.id" @keydown="onKeydown">
    <div class="task-card__head">
      <AppIcon class="routine-card__mark" name="routines" :size="14" />
      <RouterLink class="task-card__link" :to="taskLink(task.id)" :title="name" draggable="false" data-card-link>
        <MarkedText :text="name" :words="board.asked.words" />
      </RouterLink>
      <div class="task-card__menu">
        <AppMenu :items="menu" :label="`More for “${name}”`" button-class="icon-btn sm" :disabled="actions.busy(task)" @select="actions.run(task, $event)" />
      </div>
    </div>
    <div class="task-card__foot">
      <span v-if="project" :title="`Project ${project}`">{{ project }}</span>
      <span v-if="task.routine_daily">{{ timesText(task) }}</span>
      <span :title="dateTime(task.routine_next_run)">{{ next }}</span>
      <span :title="dateTime(task.routine_last_fired_at)">{{ last }}</span>
    </div>
    <div class="routine-card__controls">
      <span class="routine-card__schedule">
        <RoutineInterval v-if="!task.routine_daily" :routine="task" label="How often it runs" :disabled="routine.busy(task)" @change="routine.schedule(task, $event)" />
        <AppSwitch :on="!!task.routine_enabled" :label="`Runs “${name}” on schedule`" hide-label :busy="routine.busy(task)" @change="routine.schedule(task, { enabled: $event })" />
      </span>
      <button type="button" class="btn quiet" title="Make a task of it now" :disabled="routine.busy(task)" @click="routine.runNow(task)">Run now</button>
    </div>
  </article>
</template>

<style scoped src="./card.css"></style>
<style scoped>
.routine-card__mark {
  flex: none;
  margin-top: 2px;
  color: var(--ink-3);
}
.routine-card__controls {
  position: relative;
  z-index: 1;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px 10px;
}
.routine-card__schedule {
  display: flex;
  align-items: center;
  gap: 10px;
}
</style>
