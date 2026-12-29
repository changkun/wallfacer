<script setup lang="ts">
// The tasks that go no further without the person, under the field of a new chat.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import { ago } from '../lib/format';
import { BOARD, taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { taskName } from '../task/dependencies';
import { notesOf } from '../task/notes';
import StateGlyph from '../ui/StateGlyph.vue';
import { useNeedsYou } from './work';

/** So many are there at once; the board has all of them. */
const MOST = 4;

const now = useNow();
const all = useNeedsYou();
const shown = computed(() => all.value.slice(0, all.value.length > MOST ? MOST - 1 : MOST));
const why = (task: Task) => notesOf(task, { now: now.value, dependencies: [] }).find((n) => n.tone === 'err' || n.tone === 'warn')?.text ?? 'Ready to review';
</script>

<template>
  <section class="needs" aria-labelledby="needs-you">
    <h2 id="needs-you" class="needs__title">Needs you</h2>
    <RouterLink v-for="task in shown" :key="task.id" class="needs__row" :to="taskLink(task.id)">
      <StateGlyph :glyph="task.status === 'failed' ? 'failed' : 'wait'" label="" />
      <span class="needs__name">{{ taskName(task) }}</span>
      <span class="needs__why">{{ why(task) }}</span>
      <span class="needs__when">{{ ago(task.updated_at, now) }}</span>
    </RouterLink>
    <RouterLink v-if="all.length > shown.length" class="needs__row needs__more" :to="BOARD">{{ all.length - shown.length }} more on the board</RouterLink>
  </section>
</template>

<style scoped>
.needs {
  display: flex;
  flex-direction: column;
}
.needs__title {
  margin: 0 0 4px;
  padding: 0 10px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.needs__row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 40px;
  padding: 0 10px;
  border-radius: var(--r-sm);
  color: var(--ink-3);
}
.needs__row:hover {
  background: var(--bg-hover);
}
.needs__name {
  flex: none;
  max-width: 55%;
  overflow: hidden;
  font-weight: var(--fw-medium);
  color: var(--ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.needs__why {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.needs__when {
  flex: none;
  font-size: var(--fs-sm);
}
.needs__more {
  padding-left: 36px;
}
</style>
