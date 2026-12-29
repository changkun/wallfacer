<script setup lang="ts">
// A column of a board: its head and its cards, which are the slot. A press on the head folds it
// into a narrow strip and opens it again. A dropped card can land in the strip.
import GroupHead from '../ui/GroupHead.vue';
import type { Group } from '../ui/groups';

defineProps<{ of: Group<unknown>; filtered: boolean; folded: boolean; canFold: boolean; spent?: string }>();
const emit = defineEmits<{ fold: [] }>();
</script>

<template>
  <section class="board-column" :class="{ 'board-column--folded': folded }" data-board-column :aria-label="of.name">
    <template v-if="folded">
      <button type="button" class="board-column__strip" :title="`Expand ${of.name}`" aria-expanded="false" @click="emit('fold')"><GroupHead :of="of" :filtered="filtered" /></button>
      <slot name="strip" />
    </template>
    <div v-else class="board-column__tray">
      <header class="board-column__head frost">
        <button v-if="canFold" type="button" class="board-column__name" :title="`Collapse ${of.name}`" aria-expanded="true" @click="emit('fold')"><GroupHead :of="of" :filtered="filtered" :spent="spent" /></button>
        <GroupHead v-else :of="of" :filtered="filtered" :spent="spent" />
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
  padding: 0 4px calc(8px + var(--foot-room));
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scroll-padding: var(--head) 0 var(--foot-room);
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
.board-column__name {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  height: 26px;
  margin-left: -7px;
  padding: 0 7px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  cursor: pointer;
}
.board-column__name:hover {
  background: var(--bg-hover);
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
/* A phone has the names of the columns over them. What else is in the head concerns the
   whole column, and is at its end. */
@media (max-width: 768px) {
  .board-column__tray {
    --head: 0px;
  }
  .board-column__head {
    position: static;
    order: 1;
    height: auto;
    margin: 0;
    padding: 0;
  }
  .board-column__head::before,
  .board-column__head > :not(.board-column__controls) {
    display: none;
  }
  .board-column__controls {
    margin: 0 auto;
  }
}
</style>
