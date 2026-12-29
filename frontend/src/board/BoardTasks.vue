<script setup lang="ts">
// The tasks of the workspace, and those of the team whose board it shows, in the layout that
// the person has chosen.
import { computed } from 'vue';
import { useBoardStore } from './board';
import BoardColumns from './BoardColumns.vue';
import BoardLanes from './BoardLanes.vue';
import BoardList from './BoardList.vue';
import { useBranchFacts } from './branchFacts';
import { useDropping } from './dropping';
import { useGrouping } from './grouping';
import type { Parts } from './parts';

const board = useBoardStore();
const parts: Parts = { grouping: useGrouping(), dropping: useDropping(), factsOf: useBranchFacts(), placed: () => {} };
const { rows } = parts.grouping;

const nothingShown = computed(() => board.filtered && Object.values(board.columns).every((c) => !c.shown.length));
</script>

<template>
  <p v-if="nothingShown" class="board-none" role="status">
    {{ board.filter.trim() ? `No tasks match “${board.filter.trim()}”.` : 'No matching tasks.' }}
    <button type="button" class="btn quiet" aria-label="Clear filter" @click="board.showAll()">Clear</button>
  </p>
  <BoardList v-if="board.view.layout === 'list'" :parts="parts" />
  <BoardColumns v-else-if="rows === 'none'" :parts="parts" />
  <BoardLanes v-else :parts="parts" />
</template>

<style scoped>
.board-none {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  margin: 0;
  padding: var(--sp-4) var(--sp-5) 0;
}
</style>
