<script setup lang="ts">
// A task on the board of a team that this computer does not work on: whose it is, how it
// stands, and the one step that somebody else can do. A press anywhere on it opens it.
import { computed } from 'vue';
import type { BoardTask } from '../api/types';
import CardFrame from '../board/CardFrame.vue';
import { COLUMN_OF, SINCE } from '../board/columns';
import { cardTags } from '../board/tagBadge';
import { t, tn } from '../i18n';
import { dateTime, instant, roughly } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { isOver } from '../lib/taskStatus';
import { useNow } from '../lib/useNow';
import ProjectTile from '../projects/ProjectTile.vue';
import { underState, type Note } from '../task/notes';
import PersonMark from '../ui/PersonMark.vue';
import { nameOf, needsOf, personOf, pullName, titleOf, waitsFor, type TeamBoard } from './board';
import PullLinks from './PullLinks.vue';
import { useSeenRemarksStore } from './seen';
import { stepsOf, TEAM_STEPS, useTeamSteps, type SentStep } from './steps';

const props = withDefaults(defineProps<{
  board: TeamBoard;
  task: BoardTask;
  row?: boolean;
  /** It stands in the column of its state. */
  inColumn?: boolean;
  /** Whether something tells the cards of its board apart, see the store of the board. */
  tells?: (what: 'project' | 'person') => boolean;
  tellsTag?: (tag: string, of: readonly string[]) => boolean;
}>(), { tells: () => true, tellsTag: () => true });
const now = useNow();
const column = computed(() => COLUMN_OF[props.task.status]);
const dated = computed(() => `${SINCE[column.value]} ${dateTime(props.task.since)}`);
const waited = computed(() => (column.value === 'waiting' ? roughly(now.value - instant(props.task.since)) : ''));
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
  if (concerns && task.last_by !== you && seen.isNew(task.id, task.last_at)) return [{ text: t('New message from {0}', nameOf(view.value, task.last_by)), tone: 'warn' }];
  return [{ text: tn(task.messages, '{0} message', '{0} messages'), tone: 'neutral' }];
});
/** Where a task of the person is, since it is not here. */
const place = computed<Note[]>(() => {
  if (!mine.value || !props.board.here || isOver(props.task)) return [];
  return [props.task.carried === 'elsewhere' ? { text: t('On another computer'), tone: 'neutral' } : { text: t('Syncing to this computer'), tone: 'neutral' }];
});
// The column says the usual, and the card what is different.
const notes = computed<Note[]>(() => {
  const { task } = props;
  const { label, tone } = TASK_STATUS[task.status];
  const waits = task.status === 'backlog' ? needsOf(view.value, task) : [];
  return underState([
    ...(task.asked === view.value.you ? [{ text: t('{0} asked you', titleOf(view.value, task.asked_by)), tone: 'warn' as const }]
      : task.asked ? [{ text: t('Asked {0}', nameOf(view.value, task.asked)), tone: 'neutral' as const }] : []),
    ...(['committing', 'failed', 'cancelled'].includes(task.status) ? [{ text: label, tone }] : []),
    ...(task.needs_person ? [{ text: waitsFor(view.value, task.owner), tone: 'warn' as const }] : []),
    ...(waits.length ? [{ text: tn(waits.length, 'Blocked by {0} task', 'Blocked by {0} tasks'), tone: 'warn' as const, title: waits.map((t) => t.title).join(t(', ')) }] : []),
    ...(task.has_work ? [{ text: t('Work started'), tone: 'neutral' as const }] : []),
    ...place.value,
    ...written.value,
  ], task.status);
});
const tags = computed(() => cardTags(props.task.tags).filter((t) => props.tellsTag(t.rawTag, props.task.tags)));
const project = computed(() => (props.tells('project') ? props.board.beside(props.task.project) : ''));
/** In a line on a phone. */
const words = computed(() => [...props.task.pulls.map(pullName), props.tells('person') && owner.value ? owner.value.name : '', owner.value ? '' : t('Unassigned'), project.value]);
const offered = computed(() => {
  const allowed = stepsOf(view.value, props.task);
  return (['take', 'decline'] satisfies SentStep[]).filter((s) => allowed.includes(s));
});
</script>

<template>
  <CardFrame :to="board.link(task.id)" :name="task.title" :status="task.status" :row="row" :in-column="inColumn" wraps :notes="notes" :dated="dated" :waited="waited" :words="words" :data-task="`team:${task.id}`">
    <template v-if="owner && tells('person')" #corner>
      <span class="team-card__person" role="img" :aria-label="titleOf(view, owner.id)" :title="titleOf(view, owner.id)"><PersonMark :name="owner.name" :picture="owner.picture" :size="18" /></span>
    </template>
    <template v-if="task.pulls.length" #notes><PullLinks :of="task.pulls" /></template>
    <template #facts>
      <span v-if="project" class="task-card__named" :title="t('Project {0}', project)"><ProjectTile :project="{ id: task.project!, name: project }" :size="14" /> {{ project }}</span>
      <span v-for="t in tags" :key="t.rawTag" class="task-card__tag" :class="t.tone && `task-card__tag--${t.tone}`">{{ t.label }}</span>
      <span v-if="!owner">Unassigned</span>
      <span v-if="task.reporter !== task.owner" :title="t('Created by {0}', titleOf(view, task.reporter))">from {{ nameOf(view, task.reporter) }}</span>
    </template>
    <template v-if="offered.length" #steps>
      <button
        v-for="step in offered" :key="step" type="button" class="btn quiet reach task-card__step" :class="{ lead: step === 'take' }"
        :title="TEAM_STEPS[step].title" :disabled="steps.busy(task)" @click="steps.run(task, step)"
      >{{ TEAM_STEPS[step].label }}</button>
    </template>
  </CardFrame>
</template>

<style scoped src="../board/card.css"></style>
<style scoped src="./teamCard.css"></style>
