<script setup lang="ts">
// What of the work a person sees first: the tasks that need them, each with why and with its next
// step, and those at work. A press on a row opens the task. A task without a step that is right in
// most cases has no button, and the person looks at it first.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { Task } from '../api/types';
import { ago, instant, wholeMinutes } from '../lib/format';
import { GLYPH, TASK_STATUS } from '../lib/labels';
import { BOARD, taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import StateGlyph from '../ui/StateGlyph.vue';
import { useTaskActions } from './actions';
import { taskName } from './dependencies';
import { doingNow, listsWork, reasonOf, useWorkNow } from './now';

/** So many of each are there at once; the board has all of them. */
const MOST = 4;

const now = useNow();
const actions = useTaskActions();
const workspace = useOpenWorkspaceStore();
const { needs, atWork } = useWorkNow();
listsWork();

const row = (task: Task) => ({ task, name: taskName(task), glyph: TASK_STATUS[task.status].glyph });
function waiting(task: Task) {
  const { text, title } = reasonOf(task, now.value, workspace.state?.workspace.turns_alone ?? 0);
  const step = actions.main(task);
  return { ...row(task), why: `${text} · ${ago(task.updated_at, now.value)}`, title, step: step && { id: step, ...actions.named(task, step) } };
}
function running(task: Task) {
  const { text, since } = doingNow(task);
  // Without a step that has a name it says no more than the heading.
  return { ...row(task), why: text === GLYPH.run ? '' : text, title: undefined, step: null, time: wholeMinutes(Math.max(0, now.value - instant(since))) };
}

const first = (tasks: Task[]) => tasks.slice(0, tasks.length > MOST ? MOST - 1 : MOST);
const groups = computed(() => [
  { title: TASK_STATUS.waiting.label, rows: first(needs.value).map(waiting), all: needs.value.length },
  { title: GLYPH.run, rows: first(atWork.value).map(running), all: atWork.value.length },
].filter((g) => g.all));
</script>

<template>
  <div class="now">
    <section v-for="{ title, rows, all } in groups" :key="title" :aria-label="title">
      <h2 class="now__title">{{ title }}</h2>
      <div v-for="r in rows" :key="r.task.id" class="now__row">
        <RouterLink class="now__task" :to="taskLink(r.task.id)">
          <StateGlyph :glyph="r.glyph" label="" />
          <span class="now__text">
            <span class="now__name">{{ r.name }}</span>
            <span v-if="r.why" class="now__why" :title="r.title">{{ r.why }}</span>
          </span>
          <span v-if="'time' in r" class="now__time">{{ r.time }}</span>
        </RouterLink>
        <button
          v-if="r.step" type="button" class="btn quiet lead" :title="r.step.title" :aria-label="`${r.step.label} “${r.name}”`"
          :disabled="actions.busy(r.task)" @click="actions.run(r.task, r.step.id)"
        >{{ r.step.label }}</button>
      </div>
      <RouterLink v-if="all > rows.length" class="now__row now__more" :to="BOARD">{{ all - rows.length }} more</RouterLink>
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
  padding-right: 10px;
  border-radius: var(--r-sm);
  color: var(--ink-3);
}
.now__row:hover {
  background: var(--bg-hover);
}
/* All of the row but its button. */
.now__task {
  display: flex;
  flex: 1;
  align-items: center;
  align-self: stretch;
  gap: 10px;
  min-width: 0;
  padding: 5px 0 5px 10px;
  color: inherit;
}
.now__task > svg {
  flex: none;
}
.now__text {
  flex: 1;
  min-width: 0;
}
.now__name {
  display: block;
  overflow: hidden;
  color: var(--ink);
  line-height: 18px;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* It is why the person is here, and is never cut off. */
.now__why {
  display: block;
  color: var(--ink-2);
  font-size: var(--fs-sm);
  line-height: 17px;
  overflow-wrap: anywhere;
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
