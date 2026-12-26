<script setup lang="ts">
// A column of the board: its name, how many tasks stand in it, the controls
// that concern the whole column, and the cards.
import type { Column, ColumnId } from './columns';

defineProps<{
  id: ColumnId;
  name: string;
  column: Column<unknown>;
  filtered: boolean;
  /** What to say while no task stands in it. */
  empty: string;
}>();
</script>

<template>
  <section class="board-column" data-board-column :aria-label="name">
    <div class="board-column__tray">
      <header class="board-column__head frost">
        <span class="board-column__dot" :class="`board-column__dot--${id}`" aria-hidden="true" />
        <h2 class="board-column__name">{{ name }}</h2>
        <span class="board-column__count" :title="filtered ? 'Tasks that the filter lets through, of all in this column' : undefined">
          {{ filtered && column.all.length ? `${column.shown.length} of ${column.all.length}` : column.all.length }}
        </span>
        <span class="board-column__controls"><slot name="controls" /></span>
      </header>
      <slot name="top" />
      <slot />
      <p v-if="!column.shown.length" class="board-column__empty">{{ filtered && column.all.length ? 'No task here matches the filter.' : empty }}</p>
      <slot name="bottom" />
    </div>
  </section>
</template>

<style scoped>
/* A tray that scrolls beneath its head. Its radius less its padding is about
   the radius of the cards. */
.board-column {
  display: flex;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  border-radius: var(--r-lg);
}
.board-column__tray {
  --head: 34px;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  min-height: 0;
  padding: 0 6px 6px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scroll-padding-top: var(--head);
  background: var(--bg-sunk);
}
/* One height for all four, whatever controls stand in it. */
.board-column__head {
  --frost-on: var(--bg-sunk);
  position: sticky;
  top: 0;
  display: flex;
  align-items: center;
  gap: 7px;
  flex: none;
  height: var(--head);
  margin: 0 -6px -4px;
  padding: 0 8px 0 14px;
  border-radius: var(--r-lg) var(--r-lg) 0 0;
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
.board-column__empty {
  margin: 0;
  padding: 8px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
