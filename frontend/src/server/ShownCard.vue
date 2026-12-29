<script setup lang="ts">
// A task of a member, as far as they show it. A press anywhere on it opens it.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { COLUMN_OF, saidByColumn, SINCE } from '../board/columns';
import { ago, dateTime, plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { underState, type Note } from '../task/notes';
import NoteLine from '../task/NoteLine.vue';
import TaskNotes from '../task/TaskNotes.vue';
import PersonMark from '../ui/PersonMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { useProfileStore } from './profile';
import { pullName } from '../team/board';
import { useSeenRemarksStore } from '../team/seen';
import { isMine, needs, SHOWN, titleOf, type ShownTask } from './shownTask';

const props = defineProps<{ of: ShownTask }>();
const now = useNow();
const me = computed(() => useProfileStore().me?.id);
const seen = useSeenRemarksStore();

const task = computed(() => props.of.task);
const age = computed(() => ago(task.value.since, now.value));
const over = computed(() => task.value.status === 'done' || task.value.status === 'cancelled');
const unseen = computed(() => task.value.remarks.findLast((r) => !isMine(r, props.of, me.value) && seen.isNew(task.value.id, r.sent)));
// The column says the usual, and the card what is different.
const notes = computed<Note[]>(() => {
  const { status, remarks } = task.value;
  const { label, tone } = TASK_STATUS[status];
  const waits = needs(props.of, me.value);
  const { value: last } = unseen;
  return underState([
    ...(['committing', 'failed', 'cancelled'].includes(status) ? [{ text: label, tone }] : []),
    ...(waits ? [{ text: waits, tone: 'warn' as const }] : []),
    ...(last ? [{ text: `New message from ${last.person ? last.name || 'somebody' : props.of.person.name}`, tone: 'warn' as const }]
      : remarks.length ? [{ text: plural(remarks.length, 'message'), tone: 'neutral' as const }] : []),
  ], status);
});
const marked = computed(() => !saidByColumn(task.value.status));
const since = computed(() => `${SINCE[COLUMN_OF[task.value.status]]} ${dateTime(task.value.since)}`);
</script>

<template>
  <article class="task-card" :class="[`task-card--${TASK_STATUS[task.status].glyph}`, { 'task-card--unmarked': !marked, 'task-card--over': over }]" :data-task="task.id">
    <div v-if="marked" class="task-card__state">
      <StateGlyph :glyph="TASK_STATUS[task.status].glyph" :label="TASK_STATUS[task.status].label" />
      <time class="task-card__age" :title="since">{{ age }}</time>
    </div>
    <h3 class="team-card__title">
      <RouterLink class="task-card__link" :class="{ 'team-card__link--none': !task.title }" :to="{ query: { board: SHOWN, task: task.id } }" draggable="false">{{ titleOf(task) }}</RouterLink>
    </h3>
    <span class="task-card__corner team-card__person" role="img" :aria-label="of.person.name" :title="of.person.name"><PersonMark :name="of.person.name" :picture="of.person.picture" :size="18" /></span>
    <TaskNotes v-if="notes.length || task.pulls.length" class="task-card__notes" :notes="notes">
      <NoteLine v-if="task.pulls.length" tone="neutral">
        {{ task.pulls.length === 1 ? 'Pull request' : 'Pull requests' }}
        <a v-for="address in task.pulls" :key="address" class="team-card__pull" :href="address" target="_blank" rel="noopener noreferrer" :title="address">{{ pullName(address) }}</a>
      </NoteLine>
    </TaskNotes>
    <div class="task-card__foot"><span class="team-card__workspace" :title="of.workspace.name">{{ of.workspace.name }}</span><time v-if="!marked" class="task-card__age" :title="since">{{ age }}</time></div>
  </article>
</template>

<style scoped src="../board/card.css"></style>
<style scoped>
.team-card__title {
  margin: 0;
}
.task-card__link.team-card__link--none {
  color: var(--ink-3);
}
/* The title covers the card, and what else can be pressed lies above it. */
.team-card__pull {
  position: relative;
  z-index: 1;
  margin-right: 4px;
  color: var(--ink);
}
.team-card__pull:hover {
  text-decoration: underline;
}
.team-card__person {
  margin-right: 0;
}
.team-card__workspace {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
