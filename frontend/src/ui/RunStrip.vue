<script setup lang="ts">
// How the last runs of something ended, the oldest first: a bar for each, whose height says
// as well as its color whether it is done.
import { computed } from 'vue';
import { plural } from '../lib/format';
import { GLYPH, type Glyph } from '../lib/labels';

const props = withDefaults(defineProps<{ runs: Glyph[]; most?: number }>(), { most: 12 });
const shown = computed(() => props.runs.slice(-props.most));
const says = computed(() => {
  const times = new Map<Glyph, number>();
  for (const run of shown.value) times.set(run, (times.get(run) ?? 0) + 1);
  return `The last ${plural(shown.value.length, 'run')}: ${[...times].map(([glyph, n]) => `${n} ${GLYPH[glyph].toLowerCase()}`).join(', ')}`;
});
</script>

<template>
  <span v-if="shown.length" class="runs" role="img" :aria-label="says" :title="says"><span v-for="(run, i) in shown" :key="i" class="runs__one" :class="`runs__one--${run}`" /></span>
</template>

<style scoped>
.runs {
  display: inline-flex;
  align-items: flex-end;
  gap: 2px;
  height: 14px;
}
.runs__one {
  width: 4px;
  height: 5px;
  border-radius: calc(var(--r-xs) / 2);
  background: var(--ink-4);
}
.runs__one--done {
  height: 14px;
  background: var(--ok);
}
.runs__one--wait {
  height: 10px;
  background: var(--warn-mark);
}
.runs__one--run {
  height: 10px;
  background: var(--run);
}
.runs__one--failed {
  background: var(--err);
}
</style>
