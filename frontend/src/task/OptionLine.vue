<script setup lang="ts">
// The line under the text of a task: each control shows its value, and a menu adds those
// that are not there.
import AppMenu from '../ui/AppMenu.vue';
import type { Options } from './options';

defineProps<{ options: Options }>();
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
.option-line > * {
  min-width: 0;
  max-width: 100%;
}
@media (max-width: 720px) {
  .option-line :deep(.option-line__add) {
    width: 40px;
    height: 40px;
  }
}
</style>
