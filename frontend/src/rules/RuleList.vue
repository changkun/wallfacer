<script setup lang="ts">
// The rules of an organization, for whoever they hold for.
import { computed } from 'vue';
import type { TeamRules } from '../api/types';
import type { RuleName } from '../api/types.gen';
import { sentences } from './words';

const props = defineProps<{
  rules: TeamRules;
  /** What a rule changes here, for those that do. */
  notes?: Partial<Record<RuleName, string>>;
  /** What else holds a rule, at the end of its row. */
  holders?: Partial<Record<RuleName, string>>;
}>();
const all = computed(() => sentences(props.rules));
</script>

<template>
  <ul class="rule-list">
    <li v-for="s in all" :key="s.rule" class="row">
      <span class="row-main">
        <span class="row-title">{{ s.text }}{{ s.firm ? ' (no exceptions)' : '' }}</span>
        <span v-if="notes?.[s.rule]" class="row-help">{{ notes[s.rule] }}</span>
      </span>
      <span v-if="holders?.[s.rule]" class="row-end rule-list__holder">{{ holders[s.rule] }}</span>
    </li>
  </ul>
</template>

<style scoped>
.rule-list {
  margin: 0;
  padding: 0;
  list-style: none;
}
.rule-list .row-title {
  white-space: normal;
}
.rule-list__holder {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.rule-list > .row:first-child {
  border-top: none;
}
</style>
