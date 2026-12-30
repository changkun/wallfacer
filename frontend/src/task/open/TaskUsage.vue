<script setup lang="ts">
// What each activity on the task has used, the most expensive one first.
import { computed } from 'vue';
import type { Task } from '../../api/types';
import { t } from '../../i18n';
import { cost, count, tokens } from '../../lib/format';
import { ACTIVITY, labelOf } from '../../lib/labels';
import { inputTokens } from '../notes';

const props = defineProps<{ task: Task }>();
const usage = computed(() => Object.entries(props.task.usage_breakdown ?? {}).map(([activity, u]) => ({
  name: labelOf(ACTIVITY, activity, t('Other agent')), cost: u.cost_usd, output: u.output_tokens, cached: u.cache_read_input_tokens, input: inputTokens(u),
})).sort((a, b) => b.cost - a.cost));
</script>

<template>
  <div v-if="usage.length" class="usage">
    <table aria-label="Usage">
      <thead><tr><th>Activity</th><th title="Tokens">Input</th><th title="Tokens">Cached</th><th title="Tokens">Output</th><th>Cost</th></tr></thead>
      <tbody>
        <tr v-for="u in usage" :key="u.name"><td>{{ u.name }}</td><td :title="count(u.input)">{{ tokens(u.input) }}</td><td :title="count(u.cached)">{{ tokens(u.cached) }}</td><td :title="count(u.output)">{{ tokens(u.output) }}</td><td>{{ cost(u.cost) }}</td></tr>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.usage {
  overflow-x: auto;
}
table {
  width: 100%;
  border-collapse: collapse;
  font-variant-numeric: tabular-nums;
}
th {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
th,
td {
  height: var(--h-control);
  padding: 0 14px;
  text-align: right;
  white-space: nowrap;
}
th:first-child,
td:first-child {
  padding-left: 0;
  text-align: left;
}
th:last-child,
td:last-child {
  padding-right: 0;
}
td:not(:first-child) {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
@media (max-width: 767px) {
  th,
  td {
    padding: 0 3px;
  }
}
</style>
