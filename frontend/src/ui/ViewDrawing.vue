<script setup lang="ts">
// A page as a small drawing: a block for each thing, in the color of its state, where an
// arrangement puts it. It is decoration: the choice around it has the name.
import { computed } from 'vue';
import type { Picture } from '../lib/display';
import { GLYPH_COLOR } from '../lib/labels';
import { drawingOf, HEIGHT, WIDTH } from './drawing';

const props = defineProps<{ of: Picture }>();
const drawing = computed(() => drawingOf(props.of));
</script>

<template>
  <svg class="view-drawing" :width="WIDTH" :height="HEIGHT" :viewBox="`0 0 ${WIDTH} ${HEIGHT}`" aria-hidden="true">
    <rect v-for="(b, i) in drawing.grounds" :key="`g${i}`" v-bind="b" class="view-drawing__ground" rx="2.5" />
    <line v-for="(l, i) in drawing.lines" :key="`l${i}`" v-bind="l" class="view-drawing__line" />
    <rect v-for="(b, i) in drawing.words" :key="`w${i}`" v-bind="b" class="view-drawing__word" />
    <rect v-for="({ state, ...b }, i) in drawing.blocks" :key="`b${i}`" v-bind="b" class="view-drawing__block" rx="1.5" :fill="state ? GLYPH_COLOR[state] : 'var(--rule-2)'" />
  </svg>
</template>

<style scoped>
.view-drawing {
  flex: none;
  border-radius: var(--r-sm);
  background: var(--bg);
}
.view-drawing__ground {
  fill: var(--bg-active);
}
.view-drawing__word {
  fill: var(--rule-2);
}
.view-drawing__line {
  stroke: var(--rule-2);
}
.view-drawing__block {
  transition: fill var(--dur-hover);
}
</style>
