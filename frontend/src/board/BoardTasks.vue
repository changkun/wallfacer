<script setup lang="ts">
// The tasks of the workspace, and those of the team whose board it shows, in the layout that
// the person has chosen.
import { computed } from 'vue';
import { useUiStore } from '../stores/ui';
import EmptyPage from '../ui/EmptyPage.vue';
import { hint } from '../ui/shortcuts';
import ArchivedTasks from './ArchivedTasks.vue';
import { useBoardStore } from './board';
import BoardColumns from './BoardColumns.vue';
import BoardLanes from './BoardLanes.vue';
import BoardList from './BoardList.vue';
import { useDropping } from './dropping';
import { useBranchFacts } from './facts';
import { useGrouping } from './grouping';
import type { Parts } from './parts';

const board = useBoardStore();
const ui = useUiStore();
const parts: Parts = { grouping: useGrouping(), dropping: useDropping(), factsOf: useBranchFacts(), placed: () => {} };
const { rows } = parts.grouping;

const nothingShown = computed(() => board.filtered && Object.values(board.columns).every((c) => !c.shown.length));
const isEmpty = computed(() => !board.cards.length && !board.view.empty && board.view.finished === 'all');
</script>

<template>
  <div v-if="isEmpty" class="board-empty">
    <EmptyPage line="No tasks yet"><button type="button" class="btn" :title="`New task (${hint('newTask')})`" @click="ui.newTask = true">New task</button></EmptyPage>
    <ArchivedTasks class="board-empty__archive" />
  </div>
  <template v-else>
    <p v-if="nothingShown" class="board-none" role="status">
      {{ board.filter.trim() ? `No task on the board matches “${board.filter.trim()}”.` : 'There is no such task on the board.' }}
      <button type="button" class="btn quiet" @click="board.showAll()">Clear the filter</button>
    </p>
    <BoardList v-if="board.view.layout === 'list'" :parts="parts" />
    <BoardColumns v-else-if="rows === 'none'" :parts="parts" />
    <BoardLanes v-else :parts="parts" />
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
