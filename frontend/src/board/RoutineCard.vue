<script setup lang="ts">
// A routine on the board: when it runs next. Each run is a task of its own, on a card of its own,
// and what can be done with the routine is in its menu.
import { computed } from 'vue';
import type { Task } from '../api/types';
import { t } from '../i18n';
import { dateTime } from '../lib/format';
import { ROUTINE } from '../lib/labels';
import { taskLink } from '../lib/links';
import { steady } from '../lib/steady';
import { useNow } from '../lib/useNow';
import { modelMark } from '../models/models';
import ProjectTile from '../projects/ProjectTile.vue';
import { useProjectsStore } from '../projects/projects';
import { lastRun, nextRun, timesText } from '../routines/schedule';
import { useRulesStore } from '../rules/rules';
import { useConfigStore } from '../stores/config';
import { useTaskActions } from '../task/actions';
import { taskName } from '../task/dependencies';
import type { Note } from '../task/notes';
import AppMenu from '../ui/AppMenu.vue';
import LogoMark from '../ui/LogoMark.vue';
import MarkedText from '../ui/MarkedText.vue';
import { useBoardStore } from './board';
import { moveFocus } from './cardFocus';
import CardFrame from './CardFrame.vue';
import { SINCE } from './columns';

const props = defineProps<{ task: Task; row?: boolean; inColumn?: boolean }>();

const board = useBoardStore();
const actions = useTaskActions();
const now = useNow();
const rules = useRulesStore();
const projects = useProjectsStore();
const config = useConfigStore();

const name = computed(() => taskName(props.task));
const notes = steady<Note[]>(() => [{
  text: nextRun(props.task, now.value, rules.against('autoimplement')), tone: 'neutral',
  title: t('{0}. {1}', timesText(props.task), lastRun(props.task, now.value)),
}]);
const model = steady(() => (board.tells('model') ? modelMark(config.server, props.task) : undefined));
const project = computed(() => (board.tells('project') ? projects.nameBeside(props.task.project) : ''));
const menu = computed(() => actions.menu(props.task, actions.offered(props.task)));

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
    :to="taskLink(task.id)" :name="name" :status="task.status" icon="routines" :row="row" :in-column="inColumn" :notes="notes"
    :sign="ROUTINE" :words="[project]" :dated="`${SINCE.backlog} ${dateTime(task.created_at)}`" :data-task="task.id" @keydown="onKeydown"
  >
    <MarkedText :text="name" :words="board.asked.words" />
    <template #corner>
      <AppMenu v-if="!board.onPhone" :items="menu" :label="t('More for “{0}”', name)" button-class="icon-btn sm" :disabled="actions.busy(task)" @select="actions.run(task, $event)" />
      <LogoMark v-if="model" :name="model.logo" :label="model.name" :size="15" />
    </template>
    <template v-if="project" #facts><span class="task-card__named" :title="t('Project {0}', project)"><ProjectTile :project="{ id: task.project!, name: project }" :size="14" /> {{ project }}</span></template>
  </CardFrame>
</template>

<style scoped src="./card.css"></style>
