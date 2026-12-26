<script setup lang="ts">
// A task of a member, as far as they show it.
import { computed } from 'vue';
import type { SharedTask, TeamPerson, TeamWorkspace } from '../api/types';
import { COLUMN_OF, SINCE } from '../board/columns';
import { ago, dateTime } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useNow } from '../lib/useNow';
import type { Note } from '../task/notes';
import TaskNotes from '../task/TaskNotes.vue';
import PersonMark from '../ui/PersonMark.vue';

const props = defineProps<{
  task: SharedTask;
  workspace: TeamWorkspace;
  person: TeamPerson;
  /** It is a task of the one who looks. */
  own: boolean;
}>();
const now = useNow();

const over = computed(() => props.task.status === 'done' || props.task.status === 'cancelled');
// The column says the usual, and the card what is different.
const notes = computed<Note[]>(() => {
  const { status, needs_person: needs } = props.task;
  const { label, tone } = TASK_STATUS[status];
  return [
    ...(['committing', 'failed', 'cancelled'].includes(status) ? [{ text: label, tone }] : []),
    ...(needs ? [{ text: props.own ? 'Needs you' : `Needs ${props.person.name}`, tone: 'warn' as const }] : []),
  ];
});
const pulls = computed(() => props.task.pulls.map((address) => ({
  address, name: `#${/\/(\d+)\/?$/.exec(address)?.[1] ?? ''}`,
})));
</script>

<template>
  <article class="task-card team-card" :class="{ 'task-card--over': over }" :data-task="task.id">
    <h3 class="team-card__title" :class="{ 'team-card__title--none': !task.title }">{{ task.title || 'Untitled task' }}</h3>
    <TaskNotes v-if="notes.length || pulls.length" :notes="notes">
      <li v-if="pulls.length">
        {{ pulls.length === 1 ? 'Pull request' : 'Pull requests' }}
        <a v-for="p in pulls" :key="p.address" class="team-card__pull" :href="p.address" target="_blank" rel="noopener noreferrer" :title="p.address">{{ p.name }}</a>
      </li>
    </TaskNotes>
    <div class="task-card__foot team-card__foot">
      <span class="team-card__person"><PersonMark :name="person.name" :picture="person.picture" :size="14" /> <span class="team-card__name">{{ person.name }}</span></span>
      <span class="team-card__workspace" :title="workspace.name">{{ workspace.name }}</span>
      <time class="task-card__age" :title="`${SINCE[COLUMN_OF[task.status]]} ${dateTime(task.since, now)}`">{{ ago(task.since, now) }}</time>
    </div>
  </article>
</template>

<style scoped src="../board/card.css"></style>
<style scoped>
/* Nothing happens at a press, so nothing moves under the pointer. */
.team-card:hover {
  border-color: var(--rule);
  box-shadow: var(--sh-card);
}
.team-card.task-card--over:hover {
  box-shadow: none;
}
.team-card__title {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow: hidden;
  overflow-wrap: anywhere;
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: 1.4;
  color: var(--ink);
}
.task-card--over > .team-card__title {
  color: var(--ink-2);
}
.team-card__title--none {
  color: var(--ink-3);
}
.team-card__pull {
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
