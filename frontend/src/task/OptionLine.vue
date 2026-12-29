<script setup lang="ts" generic="Id extends string">
// The line under the text of a task: each control shows its value, and a menu adds those
// that are not there.
import AppMenu from '../ui/AppMenu.vue';
import type { Options } from './options';

defineProps<{ options: Options<Id> }>();
</script>

<template>
  <div class="option-line" role="group" aria-label="Options">
    <slot />
    <AppMenu v-if="options.more.length" :items="options.more" label="Add option" icon="add" align="start" button-class="icon-btn sm option-line__add" @select="options.open[$event] = true" />
  </div>
</template>

<style scoped>
/* The first mark stands on the edge of the text above. */
.option-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 2px 4px;
  min-width: 0;
  margin-inline: -7px;
}
/* One line for a thumb: what has no room is pushed into sight, and the plus stays there. */
@media (max-width: 860px) {
  .option-line {
    flex-wrap: nowrap;
    overflow-x: auto;
    overscroll-behavior-x: contain;
    scrollbar-width: none;
  }
  /* What could not be loaded has a line of its own. */
  .option-line:has(> [role='alert']) {
    flex-wrap: wrap;
  }
  .option-line > :deep(:not([role='alert'])) {
    flex: none;
    max-width: 70%;
  }
  .option-line > :deep(.option-line__add) {
    position: sticky;
    right: 0;
    width: 40px;
    height: 40px;
    margin-block: 0;
    background: var(--bg-card);
  }
}
</style>
