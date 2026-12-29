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
import { menuOf, useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import MarkedText from '../ui/MarkedText.vue';
import MarkTile from '../ui/MarkTile.vue';
import { useBoardStore } from './board';
import { moveFocus } from './cardFocus';

const props = defineProps<{ task: Task; row?: boolean }>();

const board = useBoardStore();
const actions = useTaskActions();
const routine = useRoutineActions();
const now = useNow();
const rules = useRulesStore();
const projects = useProjectsStore();

const name = computed(() => taskName(props.task));
const next = computed(() => nextRun(props.task, now.value, rules.against('autoimplement')));
const last = computed(() => lastRun(props.task, now.value));
const project = computed(() => (board.shows('project') ? projects.nameBeside(props.task.project) : ''));
const menu = computed(() => menuOf(board.canMoveUp(props.task.id) ? ['top', 'delete'] : ['delete']));

function onKeydown(e: KeyboardEvent) {
  const link = e.target as HTMLElement;
  if (!link.matches('[data-card-link]')) return;
  if (e.key === ' ') link.click();
  else if (e.metaKey || e.ctrlKey || e.altKey || !moveFocus(link, e.key)) return;
  e.preventDefault();
}
</script>

<template>
  <article class="task-card" :class="{ 'task-card--row': row }" :data-task="task.id" @keydown="onKeydown">
    <div class="task-card__state">
      <AppIcon class="routine-card__mark" name="routines" :size="16" />
      <span class="task-card__age" :title="`${dateTime(task.routine_next_run)}. ${last}`">{{ next }}</span>
    </div>
    <RouterLink class="task-card__link" :to="taskLink(task.id)" :title="name" draggable="false" data-card-link>
      <MarkedText :text="name" :words="board.asked.words" />
    </RouterLink>
    <span class="task-card__corner"><AppMenu :items="menu" :label="`More for “${name}”`" button-class="icon-btn sm" :disabled="actions.busy(task)" @select="actions.run(task, $event)" /></span>
    <div class="task-card__foot routine-card__foot">
      <span v-if="project" class="task-card__named" :title="`Project ${project}`"><MarkTile :name="project" :size="14" /> {{ project }}</span>
      <span v-if="task.routine_daily" class="routine-card__times" :title="timesText(task)">{{ timesText(task) }}</span>
      <span class="routine-card__controls">
        <RoutineInterval v-if="!task.routine_daily" :routine="task" label="How often it runs" :disabled="routine.busy(task)" @change="routine.schedule(task, $event)" />
        <AppSwitch :on="!!task.routine_enabled" :label="`Runs “${name}” on schedule`" hide-label :busy="routine.busy(task)" @change="routine.schedule(task, { enabled: $event })" />
        <button type="button" class="btn quiet task-card__step task-card__step--icon" aria-label="Run now" title="Make a task of it now" :disabled="routine.busy(task)" @click="routine.runNow(task)"><AppIcon name="play" :size="13" /></button>
      </span>
    </div>
  </article>
</template>

<style scoped src="./card.css"></style>
<style scoped>
.routine-card__mark {
  flex: none;
  margin: 0 5px; /* as wide as a brick */
}
.routine-card__foot {
  flex-wrap: nowrap;
}
.routine-card__times {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.routine-card__controls {
  position: relative; /* above the link */
  z-index: 1;
  display: inline-flex;
  align-items: center;
  gap: 10px;
  flex: none;
  margin-left: auto;
}
</style>
