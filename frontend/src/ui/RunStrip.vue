<script setup lang="ts">
// How the last runs of something ended, the oldest first: the state of each.
import { computed } from 'vue';
import { plural } from '../lib/format';
import { GLYPH, type Glyph } from '../lib/labels';
import StateGlyph from './StateGlyph.vue';

const props = withDefaults(defineProps<{ runs: Glyph[]; most?: number }>(), { most: 6 });
const shown = computed(() => props.runs.slice(-props.most));
const says = computed(() => {
  const times = new Map<Glyph, number>();
  for (const run of shown.value) times.set(run, (times.get(run) ?? 0) + 1);
  return `The last ${plural(shown.value.length, 'run')}: ${[...times].map(([glyph, n]) => `${n} ${GLYPH[glyph].toLowerCase()}`).join(', ')}`;
});
</script>

<template>
  <span v-if="shown.length" class="runs" role="img" :aria-label="says" :title="says"><StateGlyph v-for="(run, i) in shown" :key="i" :glyph="run" label="" :size="14" /></span>
</template>

<style scoped>
.runs {
  display: inline-flex;
  align-items: center;
  gap: 3px;
}
</style>
