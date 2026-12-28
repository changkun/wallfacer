<script setup lang="ts">
// The edge of a list beside a page. It is drawn, or moved with the arrow keys.
import { LEAST, MOST, type PaneWidth } from './paneWidth';

defineProps<{ pane: PaneWidth }>();
</script>

<template>
  <div
    class="pane-edge" role="separator" aria-orientation="vertical" aria-label="Width of the list" tabindex="0"
    :aria-valuenow="pane.width.value" :aria-valuemin="LEAST" :aria-valuemax="MOST"
    @pointerdown="pane.drag" @keydown.left.prevent="pane.step(-1)" @keydown.right.prevent="pane.step(1)"
  />
</template>

<style scoped>
.pane-edge {
  flex: none;
  z-index: 2;
  width: 7px;
  margin: 0 -4px 0 -3px;
  cursor: col-resize;
  touch-action: none;
  transition: background-color var(--dur-hover);
}
.pane-edge:hover,
.pane-edge:focus-visible {
  outline: none;
  background: var(--rule-2);
}
</style>
