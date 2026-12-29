<script setup lang="ts">
// Whether each paragraph of a prompt becomes a task of its own.
import { plural } from '../lib/format';

const split = defineModel<boolean>({ required: true });
defineProps<{ /** How many tasks those would be. */ into: number }>();
</script>

<template>
  <label class="split-choice" title="One per paragraph"><input v-model="split" type="checkbox"> Split into {{ plural(into, 'task') }}</label>
</template>

<style scoped>
.split-choice {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: var(--touch);
  padding-inline: 8px;
  font-size: var(--fs-sm);
  color: var(--ink-2);
  cursor: pointer;
}
.split-choice > input {
  margin: 0;
}
</style>
