<script setup lang="ts">
// The first thing in the backlog of a board: the place for one more task.
import AppIcon from '../ui/AppIcon.vue';

defineProps<{ title?: string }>();
defineEmits<{ press: [] }>();
</script>

<template>
  <button type="button" class="btn dashed block" aria-label="New task" :title="title" @click="$emit('press')"><AppIcon name="add" :size="14" /> New</button>
</template>
