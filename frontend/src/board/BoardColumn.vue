<script setup lang="ts">
// A column of the board: its name, how many tasks stand in it, the controls
// that concern the whole column, and the cards.
import type { Column, ColumnId } from './board';

defineProps<{
  id: ColumnId;
  name: string;
  column: Column;
  filtered: boolean;
  /** What to say while no task stands in it. */
  empty: string;
}>();
</script>

<template>
  <section class="board-column" data-board-column :aria-label="name">
    <header class="board-column__head">
      <span class="board-column__dot" :class="`board-column__dot--${id}`" aria-hidden="true" />
      <h2 class="board-column__name">{{ name }}</h2>
      <span class="board-column__count" :title="filtered ? 'Tasks that the filter lets through, of all in this column' : undefined">
        {{ filtered && column.all.length ? `${column.shown.length} of ${column.all.length}` : column.all.length }}
      </span>
      <span class="board-column__controls"><slot name="controls" /></span>
    </header>
    <div class="board-column__body">
      <slot name="top" />
      <slot />
      <p v-if="!column.shown.length" class="board-column__empty">{{ filtered && column.all.length ? 'No task here matches the filter.' : empty }}</p>
      <slot name="bottom" />
    </div>
  </section>
</template>

<style scoped>
.board-column {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
/* One height for all four, whatever controls stand in it. */
.board-column__head {
  display: flex;
  align-items: center;
  gap: 7px;
  flex: none;
  height: var(--h-control);
  padding: 0 4px;
  margin-bottom: 4px;
  white-space: nowrap;
}
.board-column__dot {
  width: 6px;
  height: 6px;
  flex: none;
  border-radius: 50%;
}
.board-column__dot--backlog { background: var(--col-backlog); }
.board-column__dot--progress { background: var(--col-progress); }
.board-column__dot--waiting { background: var(--col-waiting); }
.board-column__dot--done { background: var(--col-done); }
.board-column__name {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  color: var(--ink);
}
.board-column__count {
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.board-column__controls {
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  margin-left: auto;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
/* The tray: its radius less its padding is the radius of the cards. */
.board-column__body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  padding: 6px;
  background: var(--bg-sunk);
  border-radius: var(--r-lg);
}
.board-column__empty {
  margin: 0;
  padding: 8px 4px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
