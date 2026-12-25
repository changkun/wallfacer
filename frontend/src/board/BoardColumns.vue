<script setup lang="ts">
// The four columns. A task is dragged inside the backlog to change its place,
// and into In progress to start it. A phone shows one column at a time.
import { computed, ref } from 'vue';
import draggable from 'vuedraggable';
import type { Task, TasksArchived, TasksUnarchived, TaskUsage } from '../api/types';
import { api } from '../api/client';
import { cost, count, plural } from '../lib/format';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useRoutineActions } from '../routines/schedule';
import { useTaskActions } from '../task/actions';
import { inputTokens } from '../task/notes';
import { useAction } from '../ui/action';
import { bringIntoView, useGlide, vMarker } from '../ui/motion';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import { hint } from '../ui/shortcuts';
import ArchivedTasks from './ArchivedTasks.vue';
import type { BacklogSortMode } from './backlogSort';
import { useBoardStore } from './board';
import BoardColumn from './BoardColumn.vue';
import { useBranchFacts } from './facts';
import RoutineCard from './RoutineCard.vue';
import TaskCard from './TaskCard.vue';

const board = useBoardStore();
const workspace = useOpenWorkspaceStore();
const ui = useUiStore();
const actions = useTaskActions();
const routine = useRoutineActions();
const { behindOf, pullOf } = useBranchFacts();

const columns = computed(() => board.columns);
const nothingShown = computed(() => board.filtered && Object.values(columns.value).every((c) => !c.shown.length));

const SORTS: { value: BacklogSortMode; label: string; hint?: string }[] = [
  { value: 'manual', label: 'By hand', hint: 'Drag the tasks into order' },
  { value: 'impact', label: 'By impact', hint: 'The highest “impact” tag first' },
];
// By impact, the place of a card says nothing about when it is started.
const byHand = computed(() => board.sort === 'manual');
const ranks = computed(() => new Map(columns.value.backlog.all.map((t, i) => [t.id, i + 1])));

const limit = computed(() => workspace.state?.parallel_limit ?? 0);

// Where there is no room for four, the columns stand side by side and snap.
const grid = ref<HTMLElement | null>(null);
const cards = useGlide(grid, 'task', () => Object.values(columns.value).map((c) => c.shown.map((t) => t.id).join()).join('|'));

interface Moved { moved?: { element: Task; oldIndex: number; newIndex: number }; added?: { element: Task } }
function reorder({ moved }: Moved) {
  if (!moved) return;
  const shown = columns.value.backlog.shown.filter((t) => t.id !== moved.element.id);
  shown.splice(moved.newIndex, 0, moved.element);
  cards.placed();
  void board.drop(moved.element, shown);
}
// The card stays where it was until the server has started it.
function start({ added }: Moved) {
  if (!added) return;
  if (added.element.kind === 'routine') void routine.runNow(added.element);
  else void actions.run(added.element, 'start');
}

const done = computed(() => columns.value.done.shown);
const spent = computed(() => {
  const sum = (of: (usage: TaskUsage) => number) => done.value.reduce((n, t) => n + of(t.usage), 0);
  const total = sum((u) => u.cost_usd);
  if (!total) return null;
  return { text: cost(total), title: `${plural(done.value.length, 'task')}: ${count(sum(inputTokens))} tokens in, ${count(sum((u) => u.output_tokens))} out` };
});
const archiving = useAction(
  async () => (await api<TasksArchived>('POST', inWorkspace('/tasks/archive-done'), { ids: done.value.map((t) => t.id) })).archived ?? [],
  {
    failed: 'Not all tasks were archived.',
    done: (ids) => (ids.length ? `${plural(ids.length, 'task')} archived.` : ''),
    undo: async (ids) => { await api<TasksUnarchived>('POST', inWorkspace('/tasks/unarchive'), { ids }); },
  },
);

const inView = ref(0);
const names = ['Backlog', 'In progress', 'Waiting', 'Done'];
function onScroll() {
  const el = grid.value;
  if (el) inView.value = Math.min(names.length - 1, Math.round(el.scrollLeft / (el.scrollWidth / names.length)));
}
function goTo(i: number) {
  bringIntoView(grid.value?.children[i], { block: 'nearest', inline: 'start' });
}
</script>

<template>
  <div class="board">
    <p v-if="nothingShown" class="board__none" role="status">
      No task on the board matches “{{ board.filter.trim() }}”.
      <button type="button" class="btn quiet" @click="board.filter = ''">Clear the filter</button>
    </p>
    <div ref="grid" class="board__columns" @scroll.passive="onScroll">
      <BoardColumn id="backlog" :name="names[0]" :column="columns.backlog" :filtered="board.filtered" empty="Nothing is planned.">
        <template #controls>
          <AppSelect :model-value="board.sort" :options="SORTS" aria-label="Order of the backlog" small @update:model-value="board.setSort($event as BacklogSortMode)" />
        </template>
        <template #top>
          <button type="button" class="btn quiet block" :title="`New task (${hint('newTask')})`" @click="ui.newTask = true"><AppIcon name="add" :size="14" /> New task</button>
        </template>
        <draggable
          :model-value="columns.backlog.shown" :group="{ name: 'board', put: false }" item-key="id" class="board__list" :animation="150"
          :sort="byHand" filter="button, input" :prevent-on-filter="false" :delay="150" :delay-on-touch-only="true"
          ghost-class="board__ghost" @change="reorder"
        >
          <template #item="{ element }">
            <RoutineCard v-if="element.kind === 'routine'" :task="element" />
            <TaskCard v-else :task="element" :rank="byHand ? ranks.get(element.id) : undefined" :behind="behindOf(element.id)" :pull="pullOf(element.id)" />
          </template>
        </draggable>
      </BoardColumn>

      <BoardColumn id="progress" :name="names[1]" :column="columns.progress" :filtered="board.filtered" empty="No agent is working.">
        <template #controls>
          <span v-if="limit" title="How many tasks may run at the same time in this workspace">at most {{ limit }}</span>
        </template>
        <draggable
          :model-value="columns.progress.shown" :group="{ name: 'board', pull: false }" item-key="id" class="board__list board__list--target"
          :sort="false" ghost-class="board__ghost" @change="start"
        >
          <template #item="{ element }"><TaskCard :task="element" :pull="pullOf(element.id)" /></template>
        </draggable>
      </BoardColumn>

      <BoardColumn id="waiting" :name="names[2]" :column="columns.waiting" :filtered="board.filtered" empty="Nothing waits for you.">
        <TaskCard v-for="t in columns.waiting.shown" :key="t.id" :task="t" :behind="behindOf(t.id)" :pull="pullOf(t.id)" />
      </BoardColumn>

      <BoardColumn id="done" :name="names[3]" :column="columns.done" :filtered="board.filtered" empty="Nothing is finished yet.">
        <template #controls>
          <span v-if="spent" :title="spent.title">{{ spent.text }}</span>
          <button
            v-if="done.length" type="button" class="btn quiet" :disabled="archiving.busy()"
            :title="board.filtered ? 'Take the tasks shown here off the board' : 'Take all finished tasks off the board'" @click="archiving.run()"
          >{{ board.filtered ? 'Archive these' : 'Archive all' }}</button>
        </template>
        <TaskCard v-for="t in done" :key="t.id" :task="t" :pull="pullOf(t.id)" />
        <template #bottom><ArchivedTasks /></template>
      </BoardColumn>
    </div>
    <nav v-marker class="board__jump seg" aria-label="Columns">
      <button v-for="(name, i) in names" :key="name" type="button" :aria-current="inView === i ? 'true' : undefined" class="seg-btn" :class="{ on: inView === i }" @click="goTo(i)">{{ name }}</button>
    </nav>
  </div>
</template>

<style scoped>
.board {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.board__none {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin: 0;
  padding: var(--sp-4) var(--sp-5) 0;
}
.board__columns {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: repeat(4, minmax(230px, 1fr));
  /* Without a height of their own the columns would grow with their cards. */
  grid-template-rows: minmax(0, 1fr);
  gap: var(--sp-4);
  padding: var(--sp-4) var(--sp-5) var(--sp-5);
  overflow-x: auto;
}
.board__list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
/* The whole tray takes a dropped card, not only the part that has cards. */
.board__list--target {
  flex: 1 0 60px;
  order: 1;
}
.board__list:not(.board__list--target, :has(> *)) {
  display: none;
}
.board__ghost {
  opacity: 0.45;
}
.board__jump {
  display: none;
}
@media (max-width: 768px) {
  .board__columns {
    grid-template-columns: none;
    grid-auto-flow: column;
    grid-auto-columns: 100%;
    gap: calc(2 * var(--sp-4));
    padding: var(--sp-3) var(--sp-4);
    scroll-padding-inline: var(--sp-4);
    scroll-snap-type: x mandatory;
    scrollbar-width: none;
  }
  .board__columns > * {
    scroll-snap-align: start;
  }
  .board__jump {
    display: flex;
    flex: none;
    margin: 0 var(--sp-4) var(--sp-3);
  }
  .board__jump > button {
    flex: 1;
    justify-content: center;
    height: 32px;
  }
}
</style>
