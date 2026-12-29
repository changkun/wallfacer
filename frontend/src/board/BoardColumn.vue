<script setup lang="ts">
// A column of a board: its head and its cards, which are the slot. One with nothing in it is a
// narrow strip, which opens with a press and in which a dropped card can land.
import type { Column, Head } from './columns';
import GroupHead from './GroupHead.vue';

defineProps<{ of: Head & Column<unknown>; filtered: boolean; folded: boolean; spent?: string }>();
const emit = defineEmits<{ open: [] }>();
</script>

<template>
  <section class="board-column" :class="{ 'board-column--folded': folded }" data-board-column :aria-label="of.name">
    <template v-if="folded">
      <button type="button" class="board-column__strip" :title="`Show ${of.name}`" @click="emit('open')"><GroupHead :of="of" :filtered="filtered" /></button>
      <slot name="strip" />
    </template>
    <div v-else class="board-column__tray">
      <header class="board-column__head frost">
        <GroupHead :of="of" :filtered="filtered" :spent="spent" />
        <span class="board-column__controls"><slot name="controls" /></span>
      </header>
      <slot name="top" />
      <slot />
      <slot name="bottom" />
    </div>
  </section>
</template>

<style scoped>
.board-column {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  border-radius: var(--r-xl);
}
.board-column__tray {
  --head: 36px;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
  min-height: 0;
  padding: 0 4px 8px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scroll-padding-top: var(--head);
}
/* One height for all, whatever controls stand in it. */
.board-column__head {
  --frost-on: var(--bg);
  position: sticky;
  top: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
  height: var(--head);
  margin-bottom: -4px;
  padding: 0 2px 0 13px; /* the mark stands over those of the cards */
  white-space: nowrap;
}
.board-column__controls {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-left: auto;
}
.board-column--folded {
  align-items: center;
  background: var(--bg-sunk);
}
.board-column__strip {
  position: relative;
  flex: 1;
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 14px 0;
  border: none;
  background: none;
  writing-mode: vertical-rl;
  cursor: pointer;
}
.board-column__strip > :deep(svg) {
  flex: none;
}
.board-column__strip:hover {
  background: var(--bg-hover);
}
</style>
