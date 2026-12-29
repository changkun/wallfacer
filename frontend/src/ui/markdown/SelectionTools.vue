<script setup lang="ts">
// The tools over a text that is selected, for as long as it is. A press on one leaves it selected.
import { computed, ref } from 'vue';
import { usePlace } from '../place';
import FormatBar from './FormatBar.vue';
import type { Format } from './formats';
import type { Selected } from './selected';

const props = defineProps<{ of: Selected | null; on: readonly Format[] }>();
const emit = defineEmits<{ use: [Format] }>();

const panel = ref<HTMLElement | null>(null);
const style = usePlace(computed(() => props.of), panel, () => !!props.of, { above: true });
</script>

<template>
  <div ref="panel" class="selection-tools" :style="style"><FormatBar :on="on" @use="emit('use', $event)" /></div>
</template>

<style scoped>
/* As wide as the tools that a narrow field has. */
.selection-tools {
  z-index: var(--z-layer);
  box-sizing: border-box;
  width: 250px;
  padding: 3px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  box-shadow: var(--sh-pop);
}
</style>
