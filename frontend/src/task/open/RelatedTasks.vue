<script setup lang="ts">
// Other tasks that this one has to do with, and how far they are.
import { RouterLink } from 'vue-router';
import type { Question } from '../../api/types';
import type { Tone } from '../../lib/labels';
import { taskLink } from '../../lib/links';
import { useTaskStore } from '../../stores/tasks';
import { teamTaskLink } from '../../team/team';
import type { Dependency } from '../dependencies';
import { senderName } from '../messages';

defineProps<{
  title: string;
  tasks: Dependency[];
  /** What the task has asked others and has no answer to. */
  asked?: Question[];
}>();
const known = useTaskStore();

const STATE: Record<Dependency['state'], [string, Tone]> = {
  done: ['Done', 'ok'], open: ['Not done', 'warn'], never: ['Will not be done', 'err'], unknown: ['Unknown', 'neutral'],
};
</script>

<template>
  <section v-if="tasks.length || asked?.length">
    <h3>{{ title }}</h3>
    <ul>
      <li v-for="d in tasks" :key="d.id">
        <RouterLink v-if="d.state !== 'never' || known.find(d.id)" class="link" :to="d.team ? teamTaskLink(d.id) : taskLink(d.id)">{{ d.name }}</RouterLink>
        <span v-else>{{ d.name }}</span>
        <span class="state" :data-tone="STATE[d.state][1]">{{ STATE[d.state][0] }}</span>
      </li>
      <li v-for="q in asked" :key="q.id">
        <RouterLink class="link" :to="taskLink(q.task)">{{ senderName(q) }}</RouterLink>
        <span class="state">No answer yet</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
h3 {
  margin: 0 0 6px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  align-items: baseline;
  gap: 10px;
  padding: 3px 0;
}
li > :first-child {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.state {
  flex: none;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.state[data-tone="ok"] { color: var(--ok-ink); }
.state[data-tone="warn"] { color: var(--warn-ink); }
.state[data-tone="err"] { color: var(--err-ink); }
</style>
