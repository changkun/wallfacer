<script setup lang="ts">
// Chooses days of the week: seven letters side by side, those that are chosen are
// pressed. No day at all makes no sense, so the last one stays.
import { firstWeekday } from '../lib/days';
import { weekday } from '../lib/format';

defineProps<{ label: string }>();
/** 0 is Sunday. Empty for every day. */
const days = defineModel<number[]>({ required: true });

const WEEK = Array.from({ length: 7 }, (_, i) => (firstWeekday() + i) % 7);
const has = (day: number) => !days.value.length || days.value.includes(day);

function toggle(day: number) {
  const now = WEEK.filter((d) => has(d) !== (d === day));
  if (now.length) days.value = now.length === 7 ? [] : now.sort((a, b) => a - b);
}
</script>

<template>
  <div class="days-field" role="group" :aria-label="label">
    <button
      v-for="day in WEEK" :key="day" type="button" class="days-field__day" :aria-pressed="has(day)" :aria-label="weekday(day, 'long')"
      :title="weekday(day, 'long')" @click="toggle(day)"
    >{{ weekday(day).slice(0, 2) }}</button>
  </div>
</template>

<style scoped>
.days-field {
  display: flex;
  gap: 3px;
}
.days-field__day {
  flex: 1 1 0;
  min-width: 26px;
  max-width: max(34px, var(--touch));
  height: max(26px, var(--touch));
  padding: 0;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink-3);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
}
.days-field__day:hover {
  background: var(--bg-hover);
}
.days-field__day[aria-pressed='true'] {
  background: var(--bg-active);
  color: var(--ink);
}
</style>
