<script setup lang="ts">
// The cost of each round of a chat, one after the other.
import { computed } from 'vue';
import { t } from '../i18n';
import { cost } from '../lib/format';

const props = defineProps<{ costs: number[] }>();
const W = 72;
const H = 18;
const highest = computed(() => Math.max(...props.costs));
const points = computed(() => props.costs.map((c, i) => [
  props.costs.length === 1 ? W / 2 : 2 + (i / (props.costs.length - 1)) * (W - 4),
  highest.value > 0 ? H - 2 - (c / highest.value) * (H - 4) : H - 2,
]));
const says = computed(() => t('Highest: {0}. Last: {1}.', cost(highest.value), cost(props.costs.at(-1))));
</script>

<template>
  <svg class="trend" :width="W" :height="H" :viewBox="`0 0 ${W} ${H}`" role="img" :aria-label="says">
    <title>{{ says }}</title>
    <polyline :points="points.map((p) => p.join(',')).join(' ')" />
    <circle :cx="points.at(-1)![0]" :cy="points.at(-1)![1]" r="2" />
  </svg>
</template>

<style scoped>
.trend {
  vertical-align: middle;
}
.trend polyline {
  fill: none;
  stroke: var(--ink-3);
  stroke-width: 1.5;
  stroke-linejoin: round;
}
.trend circle {
  fill: var(--accent);
}
</style>
