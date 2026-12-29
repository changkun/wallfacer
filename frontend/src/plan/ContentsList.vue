<script setup lang="ts">
// The headings of the text beside it.
import type { Heading } from './useHeadings';

defineProps<{ headings: Heading[]; current: string }>();
const emit = defineEmits<{ go: [id: string] }>();
</script>

<template>
  <nav class="contents" aria-label="Contents">
    <button
      v-for="h in headings" :key="h.id" type="button" :class="{ 'is-current': h.id === current }" :aria-current="h.id === current ? 'location' : undefined"
      :style="{ '--depth': h.depth }" @click="emit('go', h.id)"
    >{{ h.text }}</button>
  </nav>
</template>

<style scoped>
.contents {
  display: flex;
  flex-direction: column;
}
.contents button {
  min-height: var(--touch);
  padding: 3px 6px 3px calc(6px + var(--depth) * 12px);
  border: none;
  border-radius: var(--r-xs);
  background: none;
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  line-height: 1.4;
  text-align: left;
  cursor: pointer;
}
.contents button:hover {
  background: var(--bg-hover);
  color: var(--ink);
}
.contents .is-current {
  color: var(--ink);
}
</style>
