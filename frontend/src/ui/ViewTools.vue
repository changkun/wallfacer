<script setup lang="ts">
// The buttons over something large, for the part of it that is in sight; see useView.
import AppIcon from './AppIcon.vue';

defineProps<{ zoomBy: (by: number) => void; showAll: () => void }>();
</script>

<template>
  <div class="view-tools" @pointerdown.stop>
    <slot />
    <button type="button" class="icon-btn" title="Smaller (-)" aria-label="Smaller" @click="zoomBy(1 / 1.3)"><AppIcon name="minus" :size="14" /></button>
    <button type="button" class="icon-btn" title="Larger (+)" aria-label="Larger" @click="zoomBy(1.3)"><AppIcon name="add" :size="14" /></button>
    <button type="button" class="icon-btn" title="Show everything (0)" aria-label="Show everything" @click="showAll"><AppIcon name="fit" :size="14" /></button>
  </div>
</template>

<style scoped>
.view-tools {
  position: absolute;
  right: 8px;
  top: 8px;
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  cursor: default;
}
</style>
