<script setup lang="ts">
// A command that the person runs in a terminal, and the button that copies it.
import CopyButton from './CopyButton.vue';

defineProps<{ command: string }>();
</script>

<template>
  <span class="command-line"><code>{{ command }}</code><CopyButton :text="command" label="Copy command" /></span>
</template>

<style scoped>
.command-line {
  display: flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  margin: 3px 0;
}
.command-line > code {
  min-width: 0;
  padding: 3px 7px;
  border-radius: var(--r-sm);
  background: var(--tint-neutral);
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
}
</style>
