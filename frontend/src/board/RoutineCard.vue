<script setup lang="ts">
// A routine on the board: when it runs, and the controls of its schedule. Each
// run is a task of its own, on a card of its own.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { taskLink } from '../lib/links';
import { steady } from '../lib/steady';
import { useNow } from '../lib/useNow';
import { modelMark } from '../models/models';
import { useProjectsStore } from '../projects/projects';
import RoutineInterval from '../routines/RoutineInterval.vue';
import { lastRun, nextRun, timesText, useRoutineActions } from '../routines/schedule';
import { useRulesStore } from '../rules/rules';
import { useConfigStore } from '../stores/config';
import { useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import type { Note } from '../task/notes';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import LogoMark from '../ui/LogoMark.vue';
import MarkedText from '../ui/MarkedText.vue';
import MarkTile from '../ui/MarkTile.vue';
import { useBoardStore } from './board';
import { moveFocus } from './cardFocus';
import CardFrame from './CardFrame.vue';

const props = defineProps<{ task: Task; row?: boolean; inColumn?: boolean }>();

const board = useBoardStore();
const actions = useTaskActions();
const routine = useRoutineActions();
const now = useNow();
const rules = useRulesStore();
const projects = useProjectsStore();
const config = useConfigStore();

const name = computed(() => taskName(props.task));
const notes = steady<Note[]>(() => [{
  text: nextRun(props.task, now.value, rules.against('autoimplement')), tone: 'neutral',
  title: `${timesText(props.task)}. ${lastRun(props.task, now.value)}`,
}]);
const model = steady(() => (board.shows('model') ? modelMark(config.server, props.task) : undefined));
const project = computed(() => (board.shows('project') ? projects.nameBeside(props.task.project) : ''));
const menu = computed(() => actions.menu(props.task, board.canMoveUp(props.task.id) ? ['top', 'delete'] : ['delete']));

function onKeydown(e: KeyboardEvent) {
  const link = e.target as HTMLElement;
  if (!link.matches('[data-card-link]')) return;
  if (e.key === ' ') link.click();
  else if (e.metaKey || e.ctrlKey || e.altKey || !moveFocus(link, e.key)) return;
  e.preventDefault();
}
</script>

<template>
  <CardFrame
    class="routine-card" :class="{ 'routine-card--row': row }"
    :to="taskLink(task.id)" :name="name" :status="task.status" icon="routines" :row="row" :in-column="inColumn" :notes="notes" :data-task="task.id" @keydown="onKeydown"
  >
    <MarkedText :text="name" :words="board.asked.words" />
    <template #corner>
      <LogoMark v-if="model" :name="model.logo" :label="model.name" :size="15" />
      <AppMenu :items="menu" :label="`More for “${name}”`" button-class="icon-btn sm" :disabled="actions.busy(task)" @select="actions.run(task, $event)" />
    </template>
    <template #facts><span v-if="project" class="task-card__named" :title="`Project ${project}`"><MarkTile :name="project" :size="14" /> {{ project }}</span></template>
    <template #steps>
      <span class="routine-card__controls">
        <RoutineInterval v-if="!task.routine_daily" :routine="task" label="Interval" :disabled="routine.busy(task)" @change="routine.schedule(task, $event)" />
        <AppSwitch :on="!!task.routine_enabled" :label="`Runs “${name}” on schedule`" hide-label :busy="routine.busy(task)" @change="routine.schedule(task, { enabled: $event })" />
        <button type="button" class="btn quiet reach task-card__step task-card__step--icon" aria-label="Run now" title="Run now" :disabled="routine.busy(task)" @click="routine.runNow(task)"><AppIcon name="play" :size="14" /></button>
      </span>
    </template>
  </CardFrame>
</template>

<style scoped src="./card.css"></style>
<style scoped>
/* What it says and its switch are in one line where there is room. */
.routine-card:not(.routine-card--row) {
  flex-flow: row wrap;
  align-items: center;
}
.routine-card:not(.routine-card--row) :deep(.task-card__title) {
  flex: 0 0 100%;
}
.routine-card:not(.routine-card--row) :deep(.task-card__state) {
  flex: 1 1 auto;
}
.routine-card:not(.routine-card--row) :deep(.task-card__foot) {
  margin-left: auto;
}
.routine-card__controls {
  position: relative; /* above the link */
  z-index: 1;
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
</style>
