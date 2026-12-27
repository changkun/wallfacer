<script setup lang="ts">
// One task on the board. The title is a link to the open task and covers the
// card, so a press anywhere opens it; what else can be pressed lies above it.
//
// A card adds to its column and does not repeat it: the notes say what the
// column does not, the buttons are the steps of a task that is under way, and
// everything else that can be done is in the menu.
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import type { LookFile } from '../api/types.gen';
import { modelName, modelOfTask } from '../models/models';
import { ago, cost, dateTime, percent, plural } from '../lib/format';
import { standing, waitsForHost } from '../landing/line';
import { taskLink } from '../lib/links';
import { plainText } from '../lib/plainText';
import { useNow } from '../lib/useNow';
import { leastOf, standingOf, usePreviews } from '../preview/previews';
import { useRulesStore } from '../rules/rules';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { STEPS, TASK_ACTIONS, mainActionFor, useTaskActions, type TaskAction } from '../task/actions';
import { taskName, useDependencies } from '../task/dependencies';
import type { TaskPull } from '../shipping/state';
import { nameOf, titleOf } from '../team/board';
import { teamNotes } from '../team/here';
import { useTeamStore } from '../team/team';
import { notesOf } from '../task/notes';
import { takenBackBy } from '../task/takeBack';
import TaskNotes from '../task/TaskNotes.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import MarkedText from '../ui/MarkedText.vue';
import { matches, type ShortcutId } from '../ui/shortcuts';
import { useBoardStore } from './board';
import { moveFocus } from './cardFocus';
import { COLUMN_OF, SINCE } from './columns';
import { hueOf } from '../lib/hue';
import { orderTags } from './tagBadge';

const props = defineProps<{
  task: Task;
  /** The place in the backlog, from 1. */
  rank?: number;
  /** How many commits the base branch is ahead. */
  behind?: number;
  /** The changes that a person looks at before they land. */
  look?: LookFile[];
  /** Its pull request, with what holds it up. */
  pull?: TaskPull;
}>();

const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();
const board = useBoardStore();
const config = useConfigStore();
const ui = useUiStore();
const previews = usePreviews();
const actions = useTaskActions();
const team = useTeamStore();
const rules = useRulesStore();
const waitsFor = useDependencies();
const now = useNow();

const name = computed(() => taskName(props.task));
const naming = computed(() => !props.task.title && !!props.task.title_generating);

// Archived tasks are not on the board, but a task may wait for one.
watch(() => (props.task.status === 'backlog' ? props.task.depends_on ?? [] : []), (ids) => {
  for (const id of ids) tasks.load(id).catch(() => { /* It stays unknown, and starting asks again. */ });
}, { immediate: true });
const notes = computed(() => [
  ...teamNotes(props.task, team, now.value),
  ...(props.task.status === 'committing' ? [standing(props.task)] : []),
  // In the line, its place there is what holds it up.
  ...notesOf(props.task, {
    now: now.value, dependencies: waitsFor(props.task), takenBack: takenBackBy(props.task, tasks.tasks),
    pull: props.task.status === 'committing' ? undefined : props.pull, look: props.look, turnsAlone: workspace.state?.workspace.turns_alone,
    implement: workspace.state?.automation.autoimplement, idleBy: rules.against('autoimplement'),
  }),
]);
// A pull request may be behind, unless its repository wants it otherwise, and then it says so itself.
const late = computed(() => (waitsForHost(props.task) ? 0 : props.behind ?? 0));

/** Who wrote it, when that is somebody else. */
const reporter = computed(() => {
  const view = team.board?.view;
  const wrote = props.task.shared && team.find(props.task.shared.id)?.reporter;
  return view && wrote && wrote !== view.you ? { name: nameOf(view, wrote), title: `${titleOf(view, wrote)} wrote it` } : null;
});

const running = computed(() => previews.of(props.task.id));
const app = computed(() => running.value && leastOf(running.value));

const excerpt = computed(() => {
  const { status, result, prompt, title } = props.task;
  const answered = status === 'waiting' || status === 'failed' || status === 'done';
  if (answered && result) return plainText(result);
  // Without a title, the first line stands in its place.
  return plainText(title ? prompt : prompt.trim().split('\n').slice(1).join('\n'));
});
const tags = computed(() => orderTags(props.task.tags ?? []));

const model = computed(() => modelOfTask(config.server, props.task));
const age = computed(() => {
  const { status, created_at, updated_at, started_at } = props.task;
  const column = COLUMN_OF[status];
  const at = column === 'backlog' ? created_at : column === 'progress' ? started_at ?? updated_at : updated_at;
  return { text: ago(at, now.value), title: `${SINCE[column]} ${dateTime(at, now.value)}` };
});

const spent = computed(() => props.task.usage?.cost_usd ?? 0);
const budget = computed(() => {
  const limit = props.task.max_cost_usd ?? 0;
  if (limit <= 0 || !['in_progress', 'waiting', 'failed'].includes(props.task.status)) return null;
  const share = Math.min(1, spent.value / limit);
  return { share, level: share >= 0.9 ? 'high' : share >= 0.7 ? 'mid' : 'low', title: `${cost(spent.value)} of ${cost(limit)} spent (${percent(share)})` };
});

const over = computed(() => props.task.status === 'done' || props.task.status === 'cancelled');
const main = computed(() => mainActionFor(props.task));
const offered = computed(() => actions.offered(props.task));
// A task that is over needs no next step; running it again is in the menu.
const steps = computed(() => (main.value ? offered.value.filter((a) => STEPS.has(a)) : []));
const menu = computed<MenuItem<TaskAction>[]>(() => offered.value.filter((a) => !steps.value.includes(a)).map((id, i, all) => ({
  id, label: TASK_ACTIONS[id].label, icon: TASK_ACTIONS[id].icon, danger: TASK_ACTIONS[id].danger,
  separated: !!TASK_ACTIONS[id].danger && !TASK_ACTIONS[all[i - 1]]?.danger,
})));

const KEYS: [ShortcutId, TaskAction[]][] = [
  ['cardStart', ['start']], ['cardPlan', ['plan']], ['cardDone', ['done']], ['cardTest', ['test']], ['cardRetry', ['resume', 'limits', 'retry']],
];
function onKeydown(e: KeyboardEvent) {
  const link = e.target as HTMLElement;
  // The buttons, the tags and the menu use the keys themselves.
  if (!link.matches('[data-card-link]')) return;
  const wanted = KEYS.find(([id]) => matches(id, e))?.[1].find((a) => offered.value.includes(a));
  if (wanted) void actions.run(props.task, wanted);
  else if (e.key === ' ') link.click();
  else if (e.metaKey || e.ctrlKey || e.altKey || !moveFocus(link, e.key)) return;
  e.preventDefault();
}

// A task that has just come from a spec is shown once.
const fresh = ref(ui.dispatchedIds.has(props.task.id));
let calm: ReturnType<typeof setTimeout> | undefined;
onMounted(() => {
  if (fresh.value) calm = setTimeout(() => { fresh.value = false; ui.consumeDispatched(props.task.id); }, 1500);
});
onBeforeUnmount(() => clearTimeout(calm));
</script>

<template>
  <article class="task-card" :class="{ 'task-card--fresh': fresh, 'task-card--over': over }" :data-task="task.id" @keydown="onKeydown">
    <div class="task-card__head">
      <RouterLink class="task-card__link" :to="taskLink(task.id)" :title="name" draggable="false" data-card-link>
        <span v-if="naming" class="task-card__naming"><AppIcon name="spinner" :size="12" /> Finding a title…</span>
        <MarkedText v-else :text="name" :words="board.asked.words" />
      </RouterLink>
      <div v-if="menu.length" class="task-card__menu">
        <AppMenu
          :items="menu" :label="`More for “${name}”`" button-class="icon-btn sm" :disabled="actions.busy(task)"
          @select="actions.run(task, $event)"
        />
      </div>
    </div>

    <TaskNotes v-if="notes.length || late || app" :notes="notes">
      <li v-if="app" :data-tone="app.phase === 'ended' ? 'warn' : 'ok'"><RouterLink class="task-card__inline" :to="taskLink(task.id, 'preview')">Preview: {{ standingOf(app).toLowerCase() }}</RouterLink></li>
      <li v-if="late" data-tone="warn">
        {{ plural(late, 'commit') }} behind
        <button type="button" class="task-card__inline" :title="TASK_ACTIONS.sync.title" :disabled="actions.busy(task)" @click="actions.run(task, 'sync')">Sync</button>
      </li>
    </TaskNotes>

    <p v-if="excerpt" class="task-card__excerpt" :class="{ 'task-card__excerpt--err': task.status === 'failed' }">
      <MarkedText :text="excerpt.slice(0, 400)" :words="board.asked.words" />
    </p>

    <ul v-if="tags.length" class="task-card__tags">
      <li v-for="t in tags" :key="t.rawTag">
        <button
          type="button" class="task-card__tag" :class="t.tone && `task-card__tag--${t.tone}`"
          :title="`Show the tasks with the tag ${t.rawTag}`" @click="board.filterByTag(t.rawTag)"
        ><i v-if="t.kind === 'label'" :style="{ background: hueOf(t.rawTag) }" />{{ t.label }}</button>
      </li>
    </ul>

    <div v-if="budget" class="task-card__budget" role="img" :aria-label="budget.title" :title="budget.title">
      <span :class="`is-${budget.level}`" :style="{ width: `${budget.share * 100}%` }" />
    </div>

    <div class="task-card__foot">
      <span v-if="rank" title="Place in the backlog">#{{ rank }}</span>
      <span v-if="reporter" :title="reporter.title">from {{ reporter.name }}</span>
      <span v-if="model" class="task-card__model" :title="`Model: ${model}`">{{ modelName(config.server, model) }}</span>
      <span v-if="task.turns">{{ plural(task.turns, 'turn') }}</span>
      <span v-if="spent">{{ cost(spent) }}</span>
      <time class="task-card__age" :title="age.title">{{ age.text }}</time>
    </div>

    <div v-if="steps.length" class="task-card__steps">
      <button
        v-for="id in steps" :key="id" type="button" class="btn quiet" :class="{ lead: id === main }"
        :title="TASK_ACTIONS[id].title" :disabled="actions.busy(task)" @click="actions.run(task, id)"
      >{{ TASK_ACTIONS[id].label }}</button>
    </div>
  </article>
</template>

<style scoped src="./card.css"></style>
