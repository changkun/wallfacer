<script setup lang="ts">
// Brings back a list at the side that was folded away: in the bar after the name of the page, so
// that the page has all of the width and the button a row to stand in.
import AppIcon from './AppIcon.vue';
import InBar from './InBar.vue';
import type { PaneWidth } from './paneWidth';

defineProps<{ pane: PaneWidth }>();
</script>

<template>
  <InBar v-if="pane.folded.value" place="beside">
    <button type="button" class="icon-btn sm show-list" title="Show list" aria-label="Show list" @click="pane.fold(false)"><AppIcon name="list" :size="16" /></button>
  </InBar>
</template>

<style scoped>
/* Before what the page has in the bar, such as its open files. */
.show-list {
  order: -1;
}
</style>
