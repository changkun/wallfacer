<script setup lang="ts">
// When a routine runs: at a time of day, or again and again after some time.
import { computed, ref } from 'vue';
import type { Daily } from '../api/types';
import { zoneHere } from '../lib/days';
import { daily as words } from '../lib/format';
import AppSegments from '../ui/AppSegments.vue';
import DaysField from '../ui/DaysField.vue';
import MinutesField from '../ui/MinutesField.vue';
import { INTERVALS, interval } from './schedule';

const daily = defineModel<Daily | null>('daily', { required: true });
/** Minutes. */
const every = defineModel<number | null>('every', { required: true });

const WAYS = [{ value: 'daily', label: 'At a time' }, { value: 'every', label: 'At an interval' }] as const;
const last = ref<Daily>(daily.value ?? { at: '09:00', days: [], zone: zoneHere() });
const way = computed({
  get: () => (daily.value ? 'daily' : 'every'),
  set: (to: 'daily' | 'every') => {
    if (daily.value) last.value = daily.value;
    daily.value = to === 'daily' ? last.value : null;
  },
});
const change = (part: Partial<Daily>) => { daily.value = { ...daily.value!, ...part }; };
</script>

<template>
  <div class="run-times">
    <AppSegments v-model="way" label="When it runs" :options="WAYS" compact />
    <template v-if="daily">
      <input type="time" class="field" :value="daily.at" aria-label="The time at which it runs" @input="change({ at: ($event.target as HTMLInputElement).value })">
      <DaysField :model-value="daily.days ?? []" label="The days on which it runs" @update:model-value="change({ days: $event })" />
      <p v-if="daily.at" class="run-times__words">{{ words(daily) }}</p>
    </template>
    <MinutesField v-else v-model="every" :presets="INTERVALS" :describe="interval" label="How often" block />
  </div>
</template>

<style scoped>
.run-times {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 8px;
}
.run-times > .seg {
  align-self: flex-start;
}
.run-times__words {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
