<script setup lang="ts">
// The tasks of the workspace in their columns, and those of the team whose board it shows.
// A task is dragged inside the backlog to change its place, and into In progress to start
// it, or to take it when nobody has it.
import { computed, nextTick, ref } from 'vue';
import draggable from 'vuedraggable';
import type { TasksArchived, TasksUnarchived, TaskUsage } from '../api/types';
import { api } from '../api/client';
import { cost, count, plural } from '../lib/format';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useRoutineActions } from '../routines/schedule';
import { useTaskActions } from '../task/actions';
import { inputTokens } from '../task/notes';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import { hint, matches } from '../ui/shortcuts';
import ArchivedTasks from './ArchivedTasks.vue';
import type { BacklogSortMode } from './backlogSort';
import { useBoardStore } from './board';
import BoardColumn from './BoardColumn.vue';
import BoardFrame from './BoardFrame.vue';
import { COLUMNS } from './columns';
import { useBranchFacts } from './facts';
import RoutineCard from './RoutineCard.vue';
import type { Placed } from './placed';
import TaskCard from './TaskCard.vue';
import TeamCard from '../team/TeamCard.vue';
import { stepsOf, useTeamSteps } from '../team/steps';
import { useTeamStore } from '../team/team';

const board = useBoardStore();
const workspace = useOpenWorkspaceStore();
const ui = useUiStore();
const team = useTeamStore();
const teamSteps = useTeamSteps(() => team.board!);
const actions = useTaskActions();
const routine = useRoutineActions();
const { behindOf, lookOf, pullOf } = useBranchFacts();

const columns = computed(() => board.columns);
const nothingShown = computed(() => board.filtered && Object.values(columns.value).every((c) => !c.shown.length));

const SORTS: { value: BacklogSortMode; label: string; hint?: string }[] = [
  { value: 'manual', label: 'By hand', hint: 'Drag the tasks into order' },
  { value: 'impact', label: 'By impact', hint: 'The highest “impact” tag first' },
];
const byHand = computed(() => board.sort === 'manual');

const limit = computed(() => workspace.state?.parallel_limit ?? 0);

const frame = ref<InstanceType<typeof BoardFrame> | null>(null);
const order = computed(() => Object.values(columns.value).map((c) => c.shown.map((t) => t.id).join()).join('|'));

interface Moved { moved?: { element: Placed; oldIndex: number; newIndex: number }; added?: { element: Placed } }
function reorder({ moved }: Moved) {
  if (!moved) return;
  const shown = columns.value.backlog.shown.filter((t) => t.id !== moved.element.id);
  shown.splice(moved.newIndex, 0, moved.element);
  frame.value?.placed();
  void board.drop(moved.element, shown);
}
async function onKeydown(e: KeyboardEvent) {
  const by = matches('cardUp', e) ? -1 : matches('cardDown', e) ? 1 : 0;
  const links = [...(e.currentTarget as Element).querySelectorAll<HTMLElement>('[data-card-link]')];
  const at = links.indexOf(e.target as HTMLElement);
  if (!by || at < 0) return;
  e.preventDefault();
  void board.move(columns.value.backlog.shown[at].id, by);
  // An element that is put elsewhere loses the focus.
  await nextTick();
  links[at].focus();
}
// The card stays where it was until the server has started it.
function start({ added }: Moved) {
  if (!added) return;
  const { task, team: other } = added.element;
  if (other) {
    if (stepsOf(team.board!.view, other).includes('take')) void teamSteps.run(other, 'take');
  } else if (task.kind === 'routine') void routine.runNow(task);
  else void actions.run(task, 'start');
}

// What others have finished is theirs to count and to put away.
const done = computed(() => columns.value.done.shown.flatMap((c) => c.task ?? []));
const spent = computed(() => {
  const sum = (of: (usage: TaskUsage) => number) => done.value.reduce((n, t) => n + of(t.usage), 0);
  const total = sum((u) => u.cost_usd);
  return total ? `${cost(total)}: ${count(sum(inputTokens))} tokens in, ${count(sum((u) => u.output_tokens))} out` : undefined;
});
const archiving = useAction(
  async () => (await api<TasksArchived>('POST', inWorkspace('/tasks/archive-done'), { ids: done.value.map((t) => t.id) })).archived,
  {
    failed: 'Not all tasks were archived.',
    done: (ids) => (ids.length ? `${plural(ids.length, 'task')} archived.` : ''),
    undo: async (ids) => { await api<TasksUnarchived>('POST', inWorkspace('/tasks/unarchive'), { ids }); },
  },
);
</script>

<template>
  <BoardFrame ref="frame" :order="order">
    <template #above>
      <p v-if="nothingShown" class="board__none" role="status">
        {{ board.filter.trim() ? `No task on the board matches “${board.filter.trim()}”.` : 'There is no such task on the board.' }}
        <button type="button" class="btn quiet" @click="board.showAll()">Clear the filter</button>
      </p>
    </template>
    <BoardColumn id="backlog" :name="COLUMNS.backlog" :column="columns.backlog" :filtered="board.filtered" empty="Nothing is planned.">
      <template #controls>
        <AppSelect :model-value="board.sort" :options="SORTS" aria-label="Order of the backlog" small @update:model-value="board.setSort($event as BacklogSortMode)" />
      </template>
      <template #top>
        <button type="button" class="btn quiet block" :title="`New task (${hint('newTask')})`" @click="ui.newTask = true"><AppIcon name="add" :size="14" /> New task</button>
      </template>
      <draggable
        :model-value="columns.backlog.shown" :group="{ name: 'board', put: false }" item-key="id" class="board__list" :animation="150"
        :sort="byHand" filter="button, input" :prevent-on-filter="false" :delay="150" :delay-on-touch-only="true"
        ghost-class="board__ghost" @change="reorder" @keydown="onKeydown"
      >
        <template #item="{ element }">
          <TeamCard v-if="element.team" :board="team.board!" :task="element.team" />
          <RoutineCard v-else-if="element.task.kind === 'routine'" :task="element.task" />
          <TaskCard v-else :task="element.task" :behind="behindOf(element.id)" :look="lookOf(element.id)" :pull="pullOf(element.id)" />
        </template>
      </draggable>
    </BoardColumn>

    <BoardColumn id="progress" :name="COLUMNS.progress" :column="columns.progress" :filtered="board.filtered" empty="No agent is working.">
      <template #controls>
        <span v-if="limit" title="How many tasks may run at the same time in this workspace">at most {{ limit }}</span>
      </template>
      <draggable
        :model-value="columns.progress.shown" :group="{ name: 'board', pull: false }" item-key="id" class="board__list board__list--target"
        :sort="false" ghost-class="board__ghost" @change="start"
      >
        <template #item="{ element }">
          <TeamCard v-if="element.team" :board="team.board!" :task="element.team" />
          <TaskCard v-else :task="element.task" :pull="pullOf(element.id)" />
        </template>
      </draggable>
    </BoardColumn>

    <BoardColumn id="waiting" :name="COLUMNS.waiting" :column="columns.waiting" :filtered="board.filtered" :empty="team.board ? 'Nothing waits for anybody.' : 'Nothing waits for you.'">
      <template v-for="c in columns.waiting.shown" :key="c.id">
        <TeamCard v-if="c.team" :board="team.board!" :task="c.team" />
        <TaskCard v-else :task="c.task" :behind="behindOf(c.id)" :look="lookOf(c.id)" :pull="pullOf(c.id)" />
      </template>
    </BoardColumn>

    <BoardColumn id="done" :name="COLUMNS.done" :column="columns.done" :filtered="board.filtered" empty="Nothing is finished yet." :about="spent">
      <template #controls>
        <button
          v-if="done.length" type="button" class="btn quiet" :disabled="archiving.busy()"
          title="Take the tasks shown here off the board" @click="archiving.run()"
        >{{ board.filtered ? 'Archive these' : 'Archive all' }}</button>
      </template>
      <template v-for="c in columns.done.shown" :key="c.id">
        <TeamCard v-if="c.team" :board="team.board!" :task="c.team" />
        <TaskCard v-else :task="c.task" :pull="pullOf(c.id)" />
      </template>
      <template #bottom><ArchivedTasks /></template>
    </BoardColumn>
  </BoardFrame>
</template>

<style scoped>
.board__none {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin: 0;
  padding: var(--sp-4) var(--sp-5) 0;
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
</style>
