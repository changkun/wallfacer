<script setup lang="ts">
// The mark of what a workflow begins and ends with: the task, and the person who gets the work.
import AppIcon from '../ui/AppIcon.vue';

withDefaults(defineProps<{ of: 'task' | 'you'; size?: number }>(), { size: 24 });
</script>

<template>
  <span class="end-mark" :class="{ 'end-mark--you': of === 'you' }" :style="{ width: `${size}px`, height: `${size}px` }" aria-hidden="true">
    <AppIcon :name="of === 'you' ? 'user' : 'board'" :size="Math.round(size * 0.54)" />
  </span>
</template>

<style scoped>
.end-mark {
  display: inline-grid;
  place-items: center;
  flex: none;
  border-radius: var(--r-sm);
  background: var(--bg-active);
  color: var(--ink-2);
}
.end-mark--you {
  border-radius: 50%;
}
</style>
