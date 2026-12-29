<script setup lang="ts">
// The tasks that need the person and those at work, as rows that open them.
import { computed, onBeforeUnmount } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import { ago, elapsed } from '../lib/format';
import type { Glyph } from '../lib/labels';
import { BOARD, taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import StateGlyph from '../ui/StateGlyph.vue';
import { taskName } from './dependencies';
import { notesOf } from './notes';
import { useWorkNow, workIsListed } from './now';

/** So many of each are there at once; the board has all of them. */
const MOST = 4;

const now = useNow();
const { needs, atWork } = useWorkNow();
workIsListed.value = true;
onBeforeUnmount(() => { workIsListed.value = false; });

const why = (task: Task) => notesOf(task, { now: now.value, dependencies: [] }).find((n) => n.tone === 'err' || n.tone === 'warn')?.text ?? 'Ready to review';
const row = (task: Task, glyph: Glyph, says: string, time: string) => ({ id: task.id, name: taskName(task), glyph, says, time });
const groups = computed(() => [
  { title: 'Waiting for you', rows: needs.value.map((t) => row(t, t.status === 'failed' ? 'failed' : 'wait', why(t), ago(t.updated_at, now.value))) },
  { title: 'Running', rows: atWork.value.map((t) => row(t, 'run', '', elapsed(t.started_at ?? t.updated_at, null, now.value))) },
].filter((g) => g.rows.length).map((g) => ({ ...g, shown: g.rows.slice(0, g.rows.length > MOST ? MOST - 1 : MOST) })));
</script>

<template>
  <div class="now">
    <section v-for="{ title, rows, shown } in groups" :key="title" :aria-label="title">
      <h2 class="now__title">{{ title }}</h2>
      <RouterLink v-for="r in shown" :key="r.id" class="now__row" :to="taskLink(r.id)">
        <StateGlyph :glyph="r.glyph" label="" />
        <span class="now__name">{{ r.name }}</span>
        <span class="now__says">{{ r.says }}</span>
        <span class="now__time">{{ r.time }}</span>
      </RouterLink>
      <RouterLink v-if="rows.length > shown.length" class="now__row now__more" :to="BOARD">{{ rows.length - shown.length }} more</RouterLink>
    </section>
  </div>
</template>

<style scoped>
.now {
  display: flex;
  flex-direction: column;
  gap: 20px;
}
.now__title {
  margin: 0 0 4px;
  padding: 0 10px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.now__row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: max(36px, var(--touch));
  padding: 0 10px;
  border-radius: var(--r-sm);
  color: var(--ink-3);
}
.now__row:hover {
  background: var(--bg-hover);
}
.now__name {
  flex: 0 1 auto;
  min-width: 0;
  max-width: 60%;
  overflow: hidden;
  color: var(--ink);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.now__says {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.now__time {
  flex: none;
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.now__more {
  padding-left: 36px;
}
</style>
