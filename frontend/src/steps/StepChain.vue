<script setup lang="ts">
// Many steps in a row, folded into one line that says which and how long they took.
import { computed, ref } from 'vue';
import { elapsed, tokens } from '../lib/format';
import type { Inside } from '../lib/paths';
import AppIcon from '../ui/AppIcon.vue';
import type { ActivityRow } from './events';
import StepRow from './StepRow.vue';
import { toolsOf } from './words';

const props = defineProps<{ rows: ActivityRow[]; folders: string[]; opens?: boolean }>();
const emit = defineEmits<{ open: [file: Inside] }>();

const failed = computed(() => props.rows.filter((r) => r.error).length);
const thought = computed(() => props.rows.reduce((sum, r) => sum + (r.tokens ?? 0), 0));
const took = computed(() => {
  const from = props.rows[0].from;
  const to = props.rows.at(-1)!.to;
  return from && to ? elapsed(from, to, to) : '';
});

/** They are drawn when somebody looks, and no more than this at a time. */
const PORTION = 200;
const portions = ref(0);
const shown = computed(() => (portions.value ? props.rows.slice(-portions.value * PORTION) : []));
const earlier = computed(() => props.rows.length - shown.value.length);
</script>

<template>
  <details class="chain" @toggle="portions ||= 1">
    <summary>
      <AppIcon name="chevron-right" :size="14" />
      <span class="chain__many">{{ tn(rows.length, '{0} step', '{0} steps') }}</span>
      <span class="chain__tools" :title="toolsOf(rows)">{{ toolsOf(rows) }}</span>
      <span class="chain__end">
        <span v-if="failed" class="chain__failed">{{ t('{0} failed', { as: 'steps' }, failed) }}</span>
        <span v-if="thought" title="Thinking">{{ tokens(thought) }} tokens</span>
        <span v-if="took">{{ took }}</span>
      </span>
    </summary>
    <button v-if="portions && earlier" type="button" class="btn quiet chain__earlier" @click="portions++">{{ Math.min(earlier, PORTION) }} earlier</button>
    <ol v-if="portions">
      <li v-for="(row, i) in shown" :key="earlier + i"><StepRow :row="row" :folders="folders" :opens="opens" @open="emit('open', $event)" /></li>
    </ol>
  </details>
</template>

<style scoped>
.chain {
  flex: 1;
  min-width: 0;
}
summary {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(26px, var(--touch));
  padding: 0 6px;
  border-radius: var(--r-sm);
  color: var(--ink-3);
  list-style: none;
  cursor: pointer;
}
summary::-webkit-details-marker {
  display: none;
}
summary:hover {
  background: var(--bg-hover);
}
summary > svg {
  transition: rotate var(--dur-hover);
}
[open] > summary > svg {
  rotate: 90deg;
}
.chain__many {
  flex: none;
  color: var(--ink-2);
  font-weight: var(--fw-medium);
}
.chain__tools {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.chain__end {
  flex: none;
  display: flex;
  gap: 8px;
  margin-left: auto;
  padding-left: 8px;
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.chain__failed {
  color: var(--err-ink);
}
.chain__earlier {
  margin: 2px 0 2px 22px;
}
ol {
  margin: 0 0 4px;
  padding: 0 0 0 22px;
  list-style: none;
}
</style>
