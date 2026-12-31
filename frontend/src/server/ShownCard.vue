<script setup lang="ts">
// A task of a member, as far as they show it. A press anywhere on it opens it.
import { computed } from 'vue';
import CardFrame from '../board/CardFrame.vue';
import { COLUMN_OF, SINCE } from '../board/columns';
import { t, tn } from '../i18n';
import { dateTime, instant, roughly } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useNow } from '../lib/useNow';
import { underState, type Note } from '../task/notes';
import PersonMark from '../ui/PersonMark.vue';
import { pullName } from '../team/board';
import PullLinks from '../team/PullLinks.vue';
import { useSeenRemarksStore } from '../team/seen';
import { useProfileStore } from './profile';
import { isMine, needs, SHOWN, titleOf, type ShownTask } from './shownTask';

const props = defineProps<{
  of: ShownTask;
  row?: boolean;
  /** There are others from which this tells it apart. */
  namesWorkspace?: boolean;
}>();
const now = useNow();
const me = computed(() => useProfileStore().me?.id);
const seen = useSeenRemarksStore();

const task = computed(() => props.of.task);
const column = computed(() => COLUMN_OF[task.value.status]);
const waited = computed(() => (column.value === 'waiting' ? roughly(now.value - instant(task.value.since)) : ''));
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
    ...(last ? [{ text: t('New message from {0}', last.person ? last.name || t('someone') : props.of.person.name), tone: 'warn' as const }]
      : remarks.length ? [{ text: tn(remarks.length, '{0} message', '{0} messages'), tone: 'neutral' as const }] : []),
  ], status);
});
const dated = computed(() => `${SINCE[column.value]} ${dateTime(task.value.since)}`);
</script>

<template>
  <CardFrame :to="{ query: { board: SHOWN, task: task.id } }" :name="titleOf(task)" :status="task.status" :row="row" in-column wraps :notes="notes" :dated="dated" :waited="waited" :words="[...task.pulls.map(pullName), of.person.name, namesWorkspace ? of.workspace.name : '']" :data-task="task.id">
    <span :class="{ 'shown-card__untitled': !task.title }">{{ titleOf(task) }}</span>
    <template #corner><span class="team-card__person" role="img" :aria-label="of.person.name" :title="of.person.name"><PersonMark :name="of.person.name" :picture="of.person.picture" :size="18" /></span></template>
    <template v-if="task.pulls.length" #notes><PullLinks :of="task.pulls" /></template>
    <template v-if="namesWorkspace" #facts><span class="task-card__tag" :title="of.workspace.name">{{ of.workspace.name }}</span></template>
  </CardFrame>
</template>

<style scoped src="../board/card.css"></style>
<style scoped src="../team/teamCard.css"></style>
<style scoped>
.shown-card__untitled {
  color: var(--ink-3);
}
</style>
