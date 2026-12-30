<script setup lang="ts">
// A task that waits for the person: why, and what they can do about it at once.
import StepButton from '../task/StepButton.vue';
import { useSteps } from '../task/steps';
import ListCard from '../ui/ListCard.vue';
import type { Asking } from './work';

const props = defineProps<{ of: Asking }>();
const steps = useSteps(() => props.of.task);
</script>

<template>
  <ListCard :name="of.name" :to="of.to" :why="of.beside" :title="of.title" :tone="of.tone"><StepButton v-for="step in steps" :key="step.label" :step="step" /></ListCard>
</template>
