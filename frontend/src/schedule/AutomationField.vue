<script setup lang="ts">
// What agents do at an event that is being written, in one control that names it.
import { computed } from 'vue';
import { t } from '../i18n';
import ValuePanel from '../ui/ValuePanel.vue';
import PlanSteps, { STEPS, type Steps } from './PlanSteps.vue';

const steps = defineModel<Steps>({ required: true });
const text = computed(() => STEPS.filter(({ id }) => steps.value[id] !== undefined && steps.value[id] !== false).map(({ label }) => label).join(t(', ')));
</script>

<template>
  <ValuePanel label="Automation" :text="text">
    <PlanSteps class="automation-field" in-form :steps="steps" @change="steps = { ...steps, ...$event }" />
  </ValuePanel>
</template>

<style scoped>
.automation-field {
  width: 232px;
  padding: 12px 14px;
}
@media (max-width: 860px) {
  .automation-field {
    padding-block: 4px;
  }
}
</style>
