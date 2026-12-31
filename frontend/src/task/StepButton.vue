<script setup lang="ts">
// The button of one step of a task that waits (`useSteps`), wherever the task is listed.
import { RouterLink } from 'vue-router';
import type { Step } from './steps';

const props = defineProps<{ step: Step }>();
const emit = defineEmits<{ done: [] }>();
async function act() {
  if (await props.step.run?.()) emit('done');
}
</script>

<template>
  <RouterLink v-if="step.to" class="btn quiet lead" :to="step.to" :aria-label="step.spoken">{{ step.label }}</RouterLink>
  <button v-else type="button" class="btn quiet lead" :class="{ merges: step.merges }" :title="step.title" :aria-label="step.spoken" :disabled="step.busy" @click="act">{{ step.label }}</button>
</template>
