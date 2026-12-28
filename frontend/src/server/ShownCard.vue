<script setup lang="ts">
// A task of a member, as far as they show it. A press anywhere on it opens it.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { COLUMN_OF, SINCE } from '../board/columns';
import { ago, dateTime, plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useNow } from '../lib/useNow';
import type { Note } from '../task/notes';
import TaskNotes from '../task/TaskNotes.vue';
import PersonMark from '../ui/PersonMark.vue';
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
  return [
    ...(['committing', 'failed', 'cancelled'].includes(status) ? [{ text: label, tone }] : []),
    ...(waits ? [{ text: waits, tone: 'warn' as const }] : []),
    ...(last ? [{ text: `New message from ${last.person ? last.name || 'somebody' : props.of.person.name}`, tone: 'warn' as const }]
      : remarks.length ? [{ text: plural(remarks.length, 'message'), tone: 'neutral' as const }] : []),
  ];
});
</script>

<template>
  <article class="task-card" :class="{ 'task-card--over': over }" :data-task="task.id">
    <h3 class="team-card__title">
      <RouterLink class="task-card__link" :class="{ 'team-card__link--none': !task.title }" :to="{ query: { board: SHOWN, task: task.id } }" draggable="false">{{ titleOf(task) }}</RouterLink>
    </h3>
    <TaskNotes v-if="notes.length || task.pulls.length" :notes="notes">
      <li v-if="task.pulls.length">
        {{ task.pulls.length === 1 ? 'Pull request' : 'Pull requests' }}
        <a v-for="address in task.pulls" :key="address" class="team-card__pull" :href="address" target="_blank" rel="noopener noreferrer" :title="address">{{ pullName(address) }}</a>
      </li>
    </TaskNotes>
    <div class="task-card__foot team-card__foot">
      <span class="team-card__person"><PersonMark :name="of.person.name" :picture="of.person.picture" :size="14" /> <span class="team-card__name">{{ of.person.name }}</span></span>
      <span class="team-card__workspace" :title="of.workspace.name">{{ of.workspace.name }}</span>
      <time class="task-card__age" :title="`${SINCE[COLUMN_OF[task.status]]} ${dateTime(task.since)}`">{{ age }}</time>
    </div>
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
/* One line, whatever the names are, and that of the person goes first. */
.team-card__foot {
  flex-wrap: nowrap;
  white-space: nowrap;
}
.team-card__person {
  display: flex;
  align-items: center;
  flex: none;
  gap: 5px;
  max-width: 60%;
}
.team-card__name,
.team-card__workspace {
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
