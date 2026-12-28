<script setup lang="ts">
// A diagram in its frame; see frames.ts. What is around it gets the presses on it.
import { computed } from 'vue';
import { pageOf, type Shown } from './frames';

const props = defineProps<{ shown: Shown }>();
const page = computed(() => pageOf(props.shown));
</script>

<template>
  <!-- The typeface is only given to a page of the same origin. -->
  <iframe class="diagram" title="Diagram" tabindex="-1" sandbox="allow-same-origin" :srcdoc="page" />
</template>

<style scoped>
.diagram {
  display: block;
  border: 0;
  /* A frame with other colors than the page would not be transparent. */
  color-scheme: light;
  pointer-events: none;
}
</style>
