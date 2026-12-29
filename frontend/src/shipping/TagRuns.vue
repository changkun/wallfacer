<script setup lang="ts">
// What a version tag started on GitHub, each with its page there.
import type { WorkflowRun } from '../api/types.gen';
import { ago } from '../lib/format';
import { useNow } from '../lib/useNow';
import StateGlyph from '../ui/StateGlyph.vue';
import { CHECK, GLYPH_OF } from './facts';

defineProps<{ runs: WorkflowRun[] }>();
const now = useNow();
</script>

<template>
  <ul class="runs">
    <li v-for="run in runs" :key="run.url">
      <StateGlyph :size="14" :glyph="GLYPH_OF[CHECK[run.state].dot]" :label="CHECK[run.state].text" />
      <a :href="run.url" target="_blank" rel="noopener">{{ run.name }}</a>
      <span>{{ CHECK[run.state].text }} · started {{ ago(run.at, now) }}</span>
    </li>
  </ul>
</template>

<style scoped>
.runs {
  margin: 0;
  padding: 0;
  list-style: none;
}
.runs li {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(28px, var(--touch));
  font-size: var(--fs-base);
}
.runs a {
  color: var(--ink);
  line-height: max(20px, var(--touch));
}
.runs a:not(:hover) {
  text-decoration: none;
}
.runs span:last-child {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
