<script setup lang="ts">
// Stands where a list at the side was folded away, and brings it back.
import AppIcon from './AppIcon.vue';
import type { PaneWidth } from './paneWidth';

defineProps<{ pane: PaneWidth }>();
</script>

<template>
  <button v-if="pane.folded.value" type="button" class="pane-rail" title="Show the list" aria-label="Show the list" @click="pane.fold(false)"><AppIcon name="sidebar" :size="15" /></button>
</template>

<style scoped>
.pane-rail {
  flex: none;
  display: flex;
  align-items: flex-start;
  justify-content: center;
  width: 30px;
  padding: calc(12px + var(--under-bar)) 0 12px;
  border: none;
  border-right: 1px solid var(--rule);
  background: var(--bg-sunk);
  color: var(--ink-3);
  cursor: pointer;
}
.pane-rail:hover {
  color: var(--ink);
}
</style>
