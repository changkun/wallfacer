<script setup lang="ts">
// How much time is between two runs of a routine, chosen where the routine is shown.
// One that runs at a time of day is changed in its dialog.
import type { Task } from '../api/types';
import MinutesField from '../ui/MinutesField.vue';
import { INTERVALS, interval, intervalOf, type RoutineTimes } from './schedule';

defineProps<{ routine: Task; label: string; disabled?: boolean }>();
const emit = defineEmits<{ change: [RoutineTimes] }>();
</script>

<template>
  <MinutesField
    :model-value="intervalOf(routine)" :presets="INTERVALS" :describe="interval" :label="label" small :disabled="disabled"
    @change="emit('change', { interval_minutes: $event })"
  />
</template>
