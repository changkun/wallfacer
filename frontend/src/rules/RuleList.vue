<script setup lang="ts">
// The rules of an organization, for whoever they hold for.
import { computed } from 'vue';
import type { TeamRules } from '../api/types';
import type { RuleName } from '../api/types.gen';
import { sentences } from './words';

const props = defineProps<{ rules: TeamRules; /** What a rule changes here, for those that do. */ notes?: Partial<Record<RuleName, string>> }>();
const all = computed(() => sentences(props.rules));
</script>

<template>
  <ul class="rule-list">
    <li v-for="s in all" :key="s.rule" class="row">
      <span class="row-main">
        <span class="row-title">{{ s.text }}{{ s.firm ? ', without exception' : '' }}</span>
        <span v-if="notes?.[s.rule]" class="row-help">{{ notes[s.rule] }}</span>
      </span>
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
.rule-list > .row:first-child {
  border-top: none;
}
</style>
