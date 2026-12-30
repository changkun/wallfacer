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
import { useBranchFacts } from './branchFacts';
import { useDropping } from './dropping';
import { useGrouping } from './grouping';
import type { Parts } from './parts';

const board = useBoardStore();
const ui = useUiStore();
const parts: Parts = { grouping: useGrouping(), dropping: useDropping(), factsOf: useBranchFacts(), placed: () => {} };
const { layout, group } = parts.grouping;

const nothingShown = computed(() => board.filtered && Object.values(board.columns).every((c) => !c.shown.length));
/**
 * Four empty columns say what a board is; a list would be a page of nothing. The heads of the
 * states lead to the finished tasks that are hidden.
 */
const isEmpty = computed(() => layout.value === 'list' && !board.cards.length && (group.value !== 'status' || !board.hidden));
</script>

<template>
  <div v-if="isEmpty" class="board-empty">
    <EmptyPage :line="board.hidden ? t('No open tasks') : t('No tasks yet')"><button type="button" class="btn" aria-label="New task" :title="t('New task ({0})', hint('newTask'))" @click="ui.newTask = true">New</button></EmptyPage>
    <ArchivedTasks class="board-empty__archive" row />
  </div>
  <template v-else>
    <p v-if="nothingShown" class="board-none" role="status">
      {{ board.filter.trim() ? t('No tasks match “{0}”.', board.filter.trim()) : t('No matching tasks.') }}
      <button type="button" class="btn quiet" aria-label="Clear filter" @click="board.showAll()">Clear</button>
    </p>
    <BoardList v-if="layout === 'list'" :parts="parts" />
    <BoardLanes v-else-if="layout === 'lanes'" :parts="parts" />
    <BoardColumns v-else :parts="parts" />
  </template>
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
