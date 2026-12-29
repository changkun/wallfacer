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
/* Two lines leave each other the room that a finger needs. */
@media (max-width: 860px) {
  .option-line {
    row-gap: calc(var(--touch) - var(--h-control-sm));
    padding-block: 5px;
  }
}
</style>
