<script setup lang="ts">
// The place for the four columns of a board. Where there is no room for four, they
// stand side by side and snap, and a phone shows one at a time. A card that changes
// its place or its column glides there; it is known by its attribute data-task.
import { ref } from 'vue';
import { bringIntoView, useGlide, vMarker } from '../ui/motion';
import { COLUMNS } from './columns';

const props = defineProps<{
  /** Changes with each change of the order of the cards. */
  order: string;
}>();

const grid = ref<HTMLElement | null>(null);
defineExpose(useGlide(grid, 'task', () => props.order));

const inView = ref(0);
const names = Object.values(COLUMNS);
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
    <slot name="above" />
    <div ref="grid" class="board__columns" @scroll.passive="onScroll"><slot /></div>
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
    gap: calc(2 * var(--sp-4));
    padding: var(--sp-3) var(--sp-4);
    scroll-padding-inline: var(--sp-4);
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
  }
  .board__jump > button {
    flex: 1;
    justify-content: center;
    height: 32px;
  }
}
</style>
