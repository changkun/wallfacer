<script setup lang="ts">
// The tasks of the workspace, and those of the team whose board it shows, in the layout that
// the person has chosen.
import { computed } from 'vue';
import { useMedia } from '../lib/useSize';
import { useUiStore } from '../stores/ui';
import EmptyPage from '../ui/EmptyPage.vue';
import { hint } from '../ui/shortcuts';
import ArchivedTasks from './ArchivedTasks.vue';
import { useBoardStore } from './board';
import BoardColumns from './BoardColumns.vue';
import BoardLanes from './BoardLanes.vue';
import BoardList from './BoardList.vue';
import { useDropping } from './dropping';
import { ONE_COLUMN } from './folding';
import { useBranchFacts } from './branchFacts';
import { useGrouping } from './grouping';
import type { Parts } from './parts';

const board = useBoardStore();
const ui = useUiStore();
const parts: Parts = { grouping: useGrouping(), dropping: useDropping(), factsOf: useBranchFacts(), placed: () => {} };
const { layout, group } = parts.grouping;
const oneColumn = useMedia(ONE_COLUMN);

const nothingShown = computed(() => board.filtered && Object.values(board.columns).every((c) => !c.shown.length));
/**
 * Four empty columns say on a computer what a board is; a phone and a list would have a page of
 * nothing. The heads of the states lead to the finished tasks that are hidden.
 */
const isEmpty = computed(() => (oneColumn.value || layout.value === 'list') && !board.cards.length && (group.value !== 'status' || !board.hidden));
</script>

<template>
  <div v-if="isEmpty" class="board-empty">
    <EmptyPage :line="board.hidden ? 'No open tasks' : 'No tasks yet'"><button type="button" class="btn" aria-label="New task" :title="`New task (${hint('newTask')})`" @click="ui.newTask = true">New</button></EmptyPage>
    <ArchivedTasks class="board-empty__archive" />
  </div>
  <template v-else>
    <p v-if="nothingShown" class="board-none" role="status">
      {{ board.filter.trim() ? `No tasks match “${board.filter.trim()}”.` : 'No matching tasks.' }}
      <button type="button" class="btn quiet" aria-label="Clear filter" @click="board.showAll()">Clear</button>
    </p>
    <BoardList v-if="layout === 'list'" :parts="parts" />
    <BoardLanes v-else-if="layout === 'lanes'" :parts="parts" />
    <BoardColumns v-else :parts="parts" />
  </template>
</template>

<style scoped>
.board-empty {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 40px;
  min-height: 0;
  padding: 12vh var(--sp-5) calc(var(--sp-5) + var(--foot-room));
  overflow-y: auto;
}
.board-empty__archive {
  align-items: center;
}
.board-none {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin: 0;
  padding: var(--sp-4) var(--sp-5) 0;
}
</style>
