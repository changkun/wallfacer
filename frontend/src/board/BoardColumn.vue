<script setup lang="ts">
// A column of a board: its head and its cards, which are the slot. A press on the head folds it
// into a narrow strip and opens it again. A dropped card can land in the strip. As a part of a page
// it has no height of its own, its head stays in sight, and folded it is its head alone.
import AppIcon from '../ui/AppIcon.vue';
import GroupHead from '../ui/GroupHead.vue';
import type { Group } from '../ui/groups';

defineProps<{ of: Group<unknown>; filtered: boolean; folded: boolean; canFold: boolean; isPart?: boolean; spent?: string }>();
const emit = defineEmits<{ fold: [] }>();
</script>

<template>
  <section class="board-column" :class="{ 'board-column--folded': folded && !isPart, 'board-column--part': isPart }" data-board-column :aria-label="of.name">
    <template v-if="folded && !isPart">
      <button type="button" class="board-column__strip" :title="t('Expand {0}', of.name)" aria-expanded="false" @click="emit('fold')"><GroupHead :of="of" :filtered="filtered" /></button>
      <slot name="strip" />
    </template>
    <div v-else class="board-column__tray">
      <header class="board-column__head cover" :class="{ 'cover--head': isPart }">
        <button v-if="canFold" type="button" class="board-column__name" :title="folded ? t('Expand {0}', of.name) : t('Collapse {0}', of.name)" :aria-expanded="!folded" @click="emit('fold')">
          <GroupHead :of="of" :filtered="filtered" :spent="spent" /><AppIcon v-if="isPart" class="board-column__turn" :name="folded ? 'chevron-right' : 'chevron-down'" :size="14" />
        </button>
        <GroupHead v-else :of="of" :filtered="filtered" :spent="spent" />
        <span class="board-column__controls"><slot name="controls" /></span>
      </header>
      <template v-if="!folded">
        <slot name="top" />
        <slot />
        <slot name="bottom" />
      </template>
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
  background: var(--bg-sunk); /* where a column ends is seen also when it has no card */
}
.board-column__tray {
  --head: 40px;
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: var(--sp-3);
  min-width: 0;
  min-height: 0;
  padding: 0 var(--sp-3) calc(var(--sp-3) + var(--foot-room));
  overflow-y: auto;
  overscroll-behavior-y: contain;
  scroll-padding: var(--head) 0 var(--foot-room);
}
/* One height for all, whatever controls stand in it. What lights up in it is as wide as the cards
   below, and its mark is as far from the side of the column as from its top. */
.board-column__head {
  --cover: var(--bg-sunk);
  position: sticky;
  top: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  gap: 8px;
  flex: none;
  height: var(--head);
  margin-bottom: -4px;
  white-space: nowrap;
}
.board-column__name {
  flex: 1;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  height: 26px;
  padding: 0 5px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  cursor: pointer;
}
.board-column__name:hover {
  background: var(--bg-hover);
}
.board-column__head > .list-head {
  padding-left: 5px;
}
.board-column__controls {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-left: auto;
}
/* Without any, the name reaches as far as the cards. */
.board-column__controls:empty {
  display: none;
}
.board-column--folded {
  align-items: center;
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
.board-column__strip:hover {
  background: var(--bg-hover);
}
/* On a page of parts the cards alone have a ground. */
.board-column--part {
  background: none;
}
.board-column--part .board-column__head {
  --cover: var(--bg);
}
.board-column--part .board-column__head > .list-head {
  padding-left: 0;
}
/* The page scrolls, and not the part. */
.board-column--part,
.board-column--part > .board-column__tray {
  overflow: visible;
}
/* The distances are those of the work of a project, which is the same list (projects/WorkTab.vue). */
.board-column--part > .board-column__tray {
  --head: var(--h-control);
  padding: 0 0 14px;
}
.board-column--part .board-column__head {
  gap: 9px;
}
/* What it fades out below itself ends where the first card begins. */
.board-column--part .board-column__head::after {
  height: 4px;
}
.board-column--part > .board-column__tray:has(.task-line) > .board-column__head {
  margin-bottom: calc(-1 * var(--sp-3));
}
.board-column--part > .board-column__tray:has(> .task-line) {
  gap: 2px;
}
.board-column--part > .board-column__tray:has(> .task-line) > .board-column__head {
  margin-bottom: -2px;
}
.board-column--part .board-column__head :deep(.list-head) {
  gap: 9px;
}
.board-column--part .board-column__name {
  height: var(--touch);
  margin-left: -7px;
  padding: 0 7px;
}
.board-column__turn {
  color: var(--ink-3);
}
</style>
