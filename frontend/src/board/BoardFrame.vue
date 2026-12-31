<script setup lang="ts">
// The place for the columns of a board. Where there is no room for all they go on at the side, and
// on a phone they are the parts of one page. A card that changes its place or its column glides
// there. A column that is not folded is between --least and --most wide. While a panel floats over
// the board the columns keep the width that they have without it, and what it covers comes into sight at the side.
import { computed, ref } from 'vue';
import { panelRoom } from '../ui/asidePane';
import EmptyPage from '../ui/EmptyPage.vue';
import { useGlide } from '../ui/motion';

const props = withDefaults(defineProps<{
  columns: { folded: boolean }[];
  /** Changes with each change of the order of the cards. */
  order: string;
  /** What the cards are known by to glide, as in data-task. */
  cards?: string;
  /** Stands in place of the parts where a phone has none. */
  empty?: string;
}>(), { cards: 'task', empty: '' });

const grid = ref<HTMLElement | null>(null);
defineExpose(useGlide(grid, props.cards, () => props.order));

const widths = computed(() => {
  const folded = props.columns.filter((c) => c.folded).length;
  const share = `(100cqw - ${folded * 44}px - ${props.columns.length + 1} * var(--sp-3)) / ${props.columns.length - folded}`;
  const open = panelRoom.value ? `max(var(--least, 224px), ${share})` : 'minmax(var(--least, 224px), var(--most, 1fr))';
  return props.columns.map((c) => (c.folded ? '44px' : open)).join(' ');
});
</script>

<template>
  <div ref="grid" class="board" :style="{ '--columns': widths }">
    <EmptyPage v-if="!columns.length && empty" :line="empty" />
    <slot />
  </div>
</template>

<style scoped>
.board {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: grid;
  grid-template-columns: var(--columns);
  /* Without a height of their own the columns would grow with their cards. */
  grid-template-rows: minmax(0, 1fr);
  /* One distance around the columns and between them, which is that of the cards within one. */
  gap: var(--sp-3);
  padding: var(--sp-3);
  padding-right: calc(var(--sp-3) + var(--panel-room, 0px));
  overflow-x: auto;
  overscroll-behavior-y: contain;
  scroll-padding-inline: var(--sp-3) calc(var(--sp-3) + var(--panel-room, 0px));
}
@media (max-width: 768px) {
  .board {
    display: block;
    padding: 0 var(--phone-side) calc(var(--sp-3) + var(--foot-room));
    overflow: hidden auto;
    scroll-padding: var(--h-control) 0 var(--foot-room);
  }
}
</style>
