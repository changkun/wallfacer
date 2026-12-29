<script setup lang="ts">
// Other tasks that this one has to do with, and how far they are.
import { RouterLink } from 'vue-router';
import type { Question } from '../../api/types';
import { TASK_STATUS, type Glyph } from '../../lib/labels';
import { taskLink } from '../../lib/links';
import { useTaskStore } from '../../stores/tasks';
import { teamTaskLink } from '../../team/team';
import StateGlyph from '../../ui/StateGlyph.vue';
import type { Dependency } from '../dependencies';
import { senderName } from '../messages';
import OpenSection from './OpenSection.vue';

defineProps<{
  title: string;
  tasks: Dependency[];
  /** What the task has asked others and has no answer to. */
  asked?: Question[];
}>();
const known = useTaskStore();

/** What became of the work decides, and the state of the task only while that is open. */
function stateOf({ id, state }: Dependency): { glyph: Glyph; label: string } {
  const task = known.find(id);
  if (state === 'done') return { glyph: 'done', label: 'Done' };
  if (state === 'never') return { glyph: 'cancelled', label: task && !task.deleted_at ? 'Cancelled' : 'Deleted' };
  if (!task) return { glyph: 'todo', label: state === 'open' ? 'Not done' : 'Unknown' };
  const { glyph, label } = TASK_STATUS[task.status];
  return { glyph, label };
}
</script>

<template>
  <OpenSection v-if="tasks.length || asked?.length" :title="title">
    <ul>
      <li v-for="d in tasks" :key="d.id">
        <StateGlyph class="mark" v-bind="stateOf(d)" :size="14" />
        <RouterLink v-if="d.state !== 'never' || known.find(d.id)" class="link name" :to="d.team ? teamTaskLink(d.id) : taskLink(d.id)">{{ d.name }}</RouterLink>
        <span v-else class="name">{{ d.name }}</span>
      </li>
      <li v-for="q in asked" :key="q.id">
        <StateGlyph class="mark" glyph="wait" label="" :size="14" />
        <RouterLink class="link name" :to="taskLink(q.task)">{{ senderName(q) }}</RouterLink>
        <span class="note">No answer yet</span>
      </li>
    </ul>
  </OpenSection>
</template>

<style scoped>
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: 8px;
  /* On a phone one line has the height that a finger needs. */
  padding: max(3px, (var(--touch) - 1lh) / 2) 0;
}
/* A row is pressed anywhere. */
.link::after {
  position: absolute;
  inset: 0;
  content: '';
}
li > .mark {
  margin-top: calc((1lh - 14px) / 2); /* in the middle of the first line */
}
.name {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.note {
  flex: none;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
