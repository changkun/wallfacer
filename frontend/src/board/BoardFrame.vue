<script setup lang="ts">
// The place for the columns of a board. Where there is no room for all, they stand side by
// side and snap, and a phone shows one at a time. A card that changes its place or its column
// glides there; it is known by its attribute data-task.
import { computed, ref } from 'vue';
import { bringIntoView, useGlide, vMarker } from '../ui/motion';

const props = defineProps<{
  columns: { id: string; name: string; folded: boolean }[];
  /** Changes with each change of the order of the cards. */
  order: string;
}>();

const grid = ref<HTMLElement | null>(null);
defineExpose(useGlide(grid, 'task', () => props.order));

const widths = computed(() => props.columns.map((c) => (c.folded ? '44px' : 'minmax(236px, 1fr)')).join(' '));
const inView = ref(0);
function onScroll() {
  const el = grid.value;
  if (el) inView.value = Math.min(props.columns.length - 1, Math.round(el.scrollLeft / (el.scrollWidth / props.columns.length)));
}
function goTo(i: number) {
  bringIntoView(grid.value?.children[i], { block: 'nearest', inline: 'start' });
}
</script>

<template>
  <div class="board">
    <div ref="grid" class="board__columns" :style="{ '--columns': widths }" @scroll.passive="onScroll"><slot /></div>
    <nav v-marker class="board__jump seg" aria-label="Columns">
      <button v-for="(c, i) in columns" :key="c.id" type="button" :aria-current="inView === i ? 'true' : undefined" class="seg-btn" :class="{ on: inView === i }" @click="goTo(i)">{{ c.name }}</button>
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
.board__columns {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: var(--columns);
  /* Without a height of their own the columns would grow with their cards. */
  grid-template-rows: minmax(0, 1fr);
  gap: 14px;
  padding: 8px var(--sp-4) var(--sp-4);
  overflow-x: auto;
  overscroll-behavior-y: contain;
}
.board__jump {
  display: none;
}
@media (max-width: 768px) {
  .board__columns {
    grid-template-columns: none;
    grid-auto-flow: column;
    grid-auto-columns: 100%;
    gap: calc(2 * var(--sp-3));
    padding: var(--sp-3);
    scroll-padding-inline: var(--sp-3);
    scroll-snap-type: x mandatory;
    scrollbar-width: none;
  }
  .board__columns > :slotted(*) {
    scroll-snap-align: start;
  }
  .board__jump {
    display: flex;
    flex: none;
    margin: 0 var(--sp-4) var(--sp-3);
    overflow-x: auto;
  }
  .board__jump > button {
    flex: 1 0 auto;
    justify-content: center;
    height: 32px;
  }
}
</style>
