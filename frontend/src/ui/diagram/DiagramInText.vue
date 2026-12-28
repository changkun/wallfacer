<script setup lang="ts">
// A diagram among the words of a text. A press anywhere on it enlarges it.
import AppIcon from '../AppIcon.vue';
import DiagramFrame from './DiagramFrame.vue';
import { enlarged } from './enlarged';
import type { Shown } from './frames';

defineProps<{ shown: Shown; canEnlarge: boolean }>();
</script>

<template>
  <!-- It has its room before the frame has loaded. -->
  <DiagramFrame class="diagram-in-text" :shown="shown" :style="{ width: `${shown.drawn.width}px`, aspectRatio: `${shown.drawn.width} / ${shown.drawn.height}` }" />
  <button v-if="canEnlarge" type="button" class="diagram-open" aria-label="Enlarge the diagram" title="Enlarge" @click="enlarged = shown">
    <AppIcon name="fit" :size="14" />
  </button>
</template>

<style scoped>
.diagram-in-text {
  max-width: 100%;
  margin: 0 auto;
}
.diagram-open {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: flex-start;
  justify-content: flex-end;
  padding: 8px;
  border: 0;
  border-radius: inherit;
  background: none;
  color: var(--ink-3);
  cursor: pointer;
}
.diagram-open:hover {
  color: var(--ink);
}
</style>
