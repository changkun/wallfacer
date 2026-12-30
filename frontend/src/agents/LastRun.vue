<script setup lang="ts">
// How the last run of an agent or a workflow ended, and when.
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import StateGlyph from '../ui/StateGlyph.vue';
import type { Run } from './usage';

defineProps<{ run: Run }>();
const now = useNow();
</script>

<template>
  <span class="last-run" :title="t('Last run: {0}', dateTime(run.at, now))"><StateGlyph :glyph="run.glyph" :size="13" /> {{ run.glyph === 'run' ? t('now', { as: 'run' }) : ago(run.at, now) }}</span>
</template>

<style scoped>
.last-run {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  color: var(--ink-3);
  font-size: var(--fs-base);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
</style>
