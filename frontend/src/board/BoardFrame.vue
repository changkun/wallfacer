<script setup lang="ts">
// The place for the columns of a board. Where there is no room for all, they stand side by
// side and snap, and a phone shows one at a time below the names of all. A card that changes
// its place or its column glides there. --least is the width of a column that is not folded.
import { computed, ref, watch } from 'vue';
import { bringIntoView, useGlide, vMarker } from '../ui/motion';

const props = withDefaults(defineProps<{
  columns: { id: string; name: string; folded: boolean; shown: unknown[] }[];
  /** Changes with each change of the order of the cards. */
  order: string;
  /** What the cards are known by to glide, as in data-task. */
  cards?: string;
}>(), { cards: 'task' });

const grid = ref<HTMLElement | null>(null);
defineExpose(useGlide(grid, props.cards, () => props.order));

const widths = computed(() => props.columns.map((c) => (c.folded ? '44px' : 'minmax(var(--least, 236px), 1fr)')).join(' '));
const inView = ref(0);
function onScroll() {
  const el = grid.value;
  if (el) inView.value = Math.min(props.columns.length - 1, Math.round(el.scrollLeft / (el.scrollWidth / props.columns.length)));
}
function goTo(i: number) {
  bringIntoView(grid.value?.children[i], { block: 'nearest', inline: 'start' });
}

const names = ref<HTMLElement | null>(null);
watch(inView, (i) => bringIntoView(names.value?.children[i], { block: 'nearest', inline: 'center' }), { flush: 'post' });
</script>

<template>
  <div class="board">
    <nav ref="names" v-marker class="board__names" aria-label="Columns">
      <button v-for="(c, i) in columns" :key="c.id" type="button" :aria-current="inView === i ? 'true' : undefined" class="tab" :class="{ on: inView === i }" @click="goTo(i)">{{ c.name }}<span class="count">{{ c.shown.length }}</span></button>
    </nav>
    <div ref="grid" class="board__columns" :style="{ '--columns': widths }" @scroll.passive="onScroll"><slot /></div>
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
.board__names {
  display: none;
}
@media (max-width: 768px) {
  .board__columns {
    grid-template-columns: none;
    grid-auto-flow: column;
    grid-auto-columns: 100%;
    gap: calc(2 * var(--sp-3));
    padding: 4px var(--sp-3) 0;
    scroll-padding-inline: var(--sp-3);
    scroll-snap-type: x mandatory;
    scrollbar-width: none;
  }
  .board__columns > :slotted(*) {
    scroll-snap-align: start;
  }
  .board__names {
    display: flex;
    flex: none;
    gap: 2px;
    margin: 0;
    padding: 6px var(--sp-3) 0;
    overflow-x: auto;
    scrollbar-width: none;
  }
  .board__names > button {
    flex: 1 0 auto;
    gap: 4px;
    padding: 0 5px; /* what is left of the width is shared by all */
    justify-content: center;
  }
}
</style>
