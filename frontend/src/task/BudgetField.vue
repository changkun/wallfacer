<script setup lang="ts">
// How much work a person expects: minutes, US dollars, or both.
import ValuePanel from '../ui/ValuePanel.vue';
import { budgetInWords } from './budget';

/** A number field gives '' while it is empty. */
const minutes = defineModel<number | ''>('minutes', { required: true });
const cost = defineModel<number | ''>('cost', { required: true });
const open = defineModel<boolean>('open', { default: false });
</script>

<template>
  <ValuePanel v-model:open="open" label="Budget" icon="speed" :text="budgetInWords(minutes, cost)" title="Budget: a guideline for the agent, not a hard limit">
    <div class="budget-field">
      <label><span>Time</span><input v-model.number="minutes" type="number" class="field" min="0" step="1" inputmode="numeric" aria-label="Time, in minutes"> minutes</label>
      <label><span>Cost</span><input v-model.number="cost" type="number" class="field" min="0" step="any" inputmode="decimal" aria-label="Cost, in US dollars"> US dollars</label>
    </div>
  </ValuePanel>
</template>

<style scoped>
.budget-field {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px;
  color: var(--ink-2);
}
.budget-field > label {
  display: flex;
  align-items: center;
  gap: 8px;
}
.budget-field > label > span {
  width: 34px;
}
.budget-field > label > .field {
  width: 80px;
}
</style>
