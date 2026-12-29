<script setup lang="ts">
// A brick that is not in the wall yet, small, for the row that speaks of the same work.
import type { Brick } from './wall';

const NAMES: Record<Brick, string> = { waits: 'Waits for you', broken: 'Failed', made: 'On its way' };
defineProps<{ brick: Brick }>();
</script>

<template>
  <svg class="brick-glyph" :class="`brick-glyph--${brick}`" width="22" height="16" viewBox="0 0 22 16" role="img" :aria-label="NAMES[brick]">
    <title>{{ NAMES[brick] }}</title>
    <template v-if="brick === 'waits'">
      <rect x="1" y="0.5" width="20" height="10.5" rx="3.5" />
      <path class="brick-glyph__ground" d="M4 15h14" />
    </template>
    <template v-else-if="brick === 'broken'">
      <path d="M4 2.5h5l2.5 4-2.5 3.5 1.5 3.5H4a3.2 3.2 0 0 1-3.2-3.2V5.7A3.2 3.2 0 0 1 4 2.5z" />
      <path d="M11.6 2.5H18a3.2 3.2 0 0 1 3.2 3.2v4.6a3.2 3.2 0 0 1-3.2 3.2h-4.9l-1.6-3.6L14 6.5z" />
    </template>
    <template v-else>
      <rect class="brick-glyph__frame" x="1.6" y="3.1" width="18.8" height="9.8" rx="3" />
      <path d="M4 2.5h7.5v11H4a3.2 3.2 0 0 1-3.2-3.2V5.7A3.2 3.2 0 0 1 4 2.5z" />
    </template>
  </svg>
</template>

<style scoped>
.brick-glyph {
  flex: none;
  display: block;
}
.brick-glyph--waits {
  fill: var(--gold);
}
.brick-glyph--broken {
  fill: var(--err);
}
.brick-glyph--made {
  fill: var(--wall-1);
}
.brick-glyph__ground {
  stroke: var(--rule-2);
  stroke-width: 2;
  stroke-linecap: round;
}
.brick-glyph__frame {
  fill: none;
  stroke: var(--wall-1);
  stroke-width: 1.4;
}
</style>
