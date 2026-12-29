<script setup lang="ts">
// The notes on a task, side by side as far as there is room. The slot takes more of them.
import NoteLine from './NoteLine.vue';
import type { Note } from './notes';

defineProps<{ notes: Note[] }>();
</script>

<template>
  <ul class="task-notes">
    <NoteLine v-for="note in notes" :key="note.text" :tone="note.tone" :title="note.title">{{ note.text }}</NoteLine>
    <slot />
  </ul>
</template>

<style scoped>
.task-notes {
  display: flex;
  flex-wrap: wrap;
  gap: 3px 12px;
  margin: 0;
  padding: 0;
  list-style: none;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-2);
}
</style>
