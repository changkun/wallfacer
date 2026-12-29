<script setup lang="ts">
// The mark of what a workflow begins and ends with: the task, and the person who gets the work.
import MarkTile from '../ui/MarkTile.vue';

defineProps<{ of: 'task' | 'you' }>();
</script>

<template>
  <MarkTile name="" :icon="of === 'you' ? 'user' : 'board'" :size="24" quiet :class="{ 'end-mark--you': of === 'you' }" />
</template>

<style scoped>
.mark-tile.end-mark--you {
  border-radius: 50%;
}
</style>
