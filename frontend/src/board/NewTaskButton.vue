<script setup lang="ts">
// The first thing in the backlog of a board: the place for one more task.
import AppIcon from '../ui/AppIcon.vue';

defineProps<{ title?: string }>();
defineEmits<{ press: [] }>();
</script>

<template>
  <button type="button" class="new-task" aria-label="New task" :title="title" @click="$emit('press')"><AppIcon name="add" :size="14" /> New</button>
</template>

<style scoped>
.new-task {
  flex: none;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  height: 36px;
  border: 1px dashed var(--rule-2);
  border-radius: var(--r-lg);
  background: none;
  font: inherit;
  font-size: var(--fs-base);
  color: var(--ink-3);
  cursor: pointer;
  transition:
    color var(--dur-hover),
    border-color var(--dur-hover);
}
.new-task:hover {
  border-color: var(--ink-4);
  color: var(--ink);
}
</style>
