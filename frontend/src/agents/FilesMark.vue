<script setup lang="ts">
// What an agent may do with the files of a task, as an icon.
import AppIcon from '../ui/AppIcon.vue';
import { FILES, type Files } from './agentForm';

defineProps<{ files: Files }>();
const ICON = { change: 'edit', read: 'eye', none: 'lock' } as const;
const nameOf = (files: Files) => FILES.find((f) => f.value === files)!.label;
</script>

<template>
  <span class="files-mark" role="img" :aria-label="nameOf(files)" :title="nameOf(files)"><AppIcon :name="ICON[files]" :size="15" /></span>
</template>

<style scoped>
.files-mark {
  display: inline-flex;
  flex: none;
  color: var(--ink-3);
}
</style>
