<script setup lang="ts">
// A task on the board of a team that this computer does not work on: whose it is, how it
// stands, and the one step that somebody else can do. A press anywhere on it opens it.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { BoardTask } from '../api/types';
import { COLUMN_OF, saidByColumn, SINCE } from '../board/columns';
import { cardTags } from '../board/tagBadge';
import type { Property } from '../board/view';
import { ago, dateTime, plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { underState, type Note } from '../task/notes';
import NoteLine from '../task/NoteLine.vue';
import TaskNotes from '../task/TaskNotes.vue';
import MarkTile from '../ui/MarkTile.vue';
import PersonMark from '../ui/PersonMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { isOver, nameOf, needsOf, personOf, pullName, titleOf, type TeamBoard } from './board';
import { useSeenRemarksStore } from './seen';
import { stepsOf, TEAM_STEPS, useTeamSteps, type SentStep } from './steps';

const props = withDefaults(defineProps<{
  board: TeamBoard;
  task: BoardTask;
  row?: boolean;
  /** It stands in the column of its state. */
  inColumn?: boolean;
  /** Whether the person wants to see something on the cards. */
  shows?: (what: Property) => boolean;
}>(), { shows: () => true });
const now = useNow();
const age = computed(() => ago(props.task.since, now.value));
const since = computed(() => `${SINCE[COLUMN_OF[props.task.status]]} ${dateTime(props.task.since)}`);
const seen = useSeenRemarksStore();
const steps = useTeamSteps(() => props.board);

const view = computed(() => props.board.view);
const owner = computed(() => personOf(view.value, props.task.owner));
const mine = computed(() => props.task.owner === view.value.you);

const written = computed<Note[]>(() => {
  const { task } = props;
  if (!task.messages) return [];
  const { you } = view.value;
  // What others say to each other is no news for everybody.
  const concerns = [task.reporter, task.owner, task.asked].includes(you);
  if (concerns && task.last_by !== you && seen.isNew(task.id, task.last_at)) return [{ text: `New message from ${nameOf(view.value, task.last_by)}`, tone: 'warn' }];
  return [{ text: plural(task.messages, 'message'), tone: 'neutral' }];
});
/** Where a task of the person is, since it is not here. */
const place = computed<Note[]>(() => {
  if (!mine.value || !props.board.here || isOver(props.task)) return [];
  return [props.task.carried === 'elsewhere' ? { text: 'On another computer of yours', tone: 'neutral' } : { text: 'Is on its way to this computer', tone: 'neutral' }];
});
// The column says the usual, and the card what is different.
const notes = computed<Note[]>(() => {
  const { task } = props;
  const { label, tone } = TASK_STATUS[task.status];
  const waits = task.status === 'backlog' ? needsOf(view.value, task) : [];
  return underState([
    ...(task.asked === view.value.you ? [{ text: `${titleOf(view.value, task.asked_by)} asks you to take it`, tone: 'warn' as const }]
      : task.asked ? [{ text: `${titleOf(view.value, task.asked)} was asked`, tone: 'neutral' as const }] : []),
    ...(['committing', 'failed', 'cancelled'].includes(task.status) ? [{ text: label, tone }] : []),
    ...(task.needs_person ? [{ text: `Needs ${nameOf(view.value, task.owner)}`, tone: 'warn' as const }] : []),
    ...(waits.length ? [{ text: `Waits for ${plural(waits.length, 'task')}`, tone: 'warn' as const, title: `Not done: ${waits.map((t) => t.title).join(', ')}` }] : []),
    ...(task.has_work ? [{ text: 'Work has begun', tone: 'neutral' as const, title: 'Whoever takes it goes on with the commits that are there' }] : []),
    ...place.value,
    ...written.value,
  ], task.status);
});
const marked = computed(() => !props.inColumn || !saidByColumn(props.task.status));
const tags = computed(() => (props.shows('tags') ? cardTags(props.task.tags) : []));
const project = computed(() => (props.shows('project') ? props.board.beside(props.task.project) : ''));
const offered = computed(() => {
  const allowed = stepsOf(view.value, props.task);
  return (['take', 'decline'] satisfies SentStep[]).filter((s) => allowed.includes(s));
});
</script>

<template>
  <article class="task-card" :class="[`task-card--${TASK_STATUS[task.status].glyph}`, { 'task-card--row': row, 'task-card--unmarked': !marked, 'task-card--over': isOver(task) }]" :data-task="`team:${task.id}`">
    <div v-if="marked" class="task-card__state">
      <StateGlyph :glyph="TASK_STATUS[task.status].glyph" :label="TASK_STATUS[task.status].label" />
      <time v-if="shows('time')" class="task-card__age" :title="since">{{ age }}</time>
    </div>
    <RouterLink class="task-card__link" :to="board.link(task.id)" :title="task.title" draggable="false" data-card-link>{{ task.title }}</RouterLink>
    <span v-if="owner && shows('person')" class="task-card__corner team-card__person" role="img" :aria-label="titleOf(view, owner.id)" :title="titleOf(view, owner.id)"><PersonMark :name="owner.name" :picture="owner.picture" :size="18" /></span>
    <TaskNotes v-if="notes.length || task.pulls.length" class="task-card__notes" :notes="notes">
      <NoteLine v-if="task.pulls.length" tone="neutral">
        {{ task.pulls.length === 1 ? 'Pull request' : 'Pull requests' }}
        <a v-for="address in task.pulls" :key="address" class="task-card__inline" :href="address" target="_blank" rel="noopener noreferrer" :title="address">{{ pullName(address) }}</a>
      </NoteLine>
    </TaskNotes>
    <div class="task-card__foot">
      <span v-if="project" class="task-card__named" :title="`Project ${project}`"><MarkTile :name="project" :size="14" /> {{ project }}</span>
      <span v-for="t in tags" :key="t.rawTag" class="task-card__tag" :class="t.tone && `task-card__tag--${t.tone}`">{{ t.label }}</span>
      <span v-if="!owner">Nobody has it</span>
      <span v-if="task.reporter !== task.owner" class="team-card__from" :title="`${titleOf(view, task.reporter)} wrote it`">from {{ nameOf(view, task.reporter) }}</span>
      <time v-if="!marked && shows('time')" class="task-card__age" :title="since">{{ age }}</time>
      <span v-if="offered.length" class="team-card__steps">
        <button
          v-for="step in offered" :key="step" type="button" class="btn task-card__step" :class="step === 'take' ? 'ghost' : 'quiet'"
          :title="TEAM_STEPS[step].title" :disabled="steps.busy(task)" @click="steps.run(task, step)"
        >{{ TEAM_STEPS[step].label }}</button>
      </span>
    </div>
  </article>
</template>

<style scoped src="../board/card.css"></style>
<style scoped>
.team-card__person {
  margin-right: 0;
}
.team-card__steps {
  display: inline-flex;
  gap: 2px;
  margin-left: auto;
}
.team-card__from {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
