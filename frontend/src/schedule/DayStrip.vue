<script setup lang="ts">
// The days of a week in one line, of which one is shown below. A dot stands under a day on
// which something takes place.
import { computed } from 'vue';
import { t } from '../i18n';
import { addDays, startOfDay } from '../lib/days';
import { date, weekday } from '../lib/format';
import { onDay, type Entry } from './entries';

const props = defineProps<{ from: number; chosen: number; entries: Entry[]; now: number }>();
defineEmits<{ choose: [day: number] }>();
const days = computed(() => Array.from({ length: 7 }, (_, i) => {
  const day = addDays(props.from, i);
  const at = new Date(day);
  return {
    day, name: weekday(at.getDay()), label: t('{0}, {1}', weekday(at.getDay(), 'long'), date(day, day)), number: at.getDate(),
    today: day === startOfDay(props.now), busy: onDay(props.entries, day).some((e) => e.event),
  };
}));
</script>

<template>
  <div class="day-strip" role="group" aria-label="Days">
    <button
      v-for="d in days" :key="d.day" type="button" class="day-strip__day" :class="{ today: d.today, busy: d.busy }" :aria-label="d.label" :aria-pressed="d.day === chosen"
      :aria-current="d.today ? 'date' : undefined" @click="$emit('choose', d.day)"
    ><span>{{ d.name }}</span><b>{{ d.number }}</b></button>
  </div>
</template>

<style scoped>
.day-strip {
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  margin-bottom: 8px;
}
.day-strip__day {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 3px;
  padding: 2px 0 8px;
}
.day-strip__day > span {
  font-size: var(--fs-xs);
  color: var(--ink-3);
}
.day-strip__day > b {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  border-radius: 50%;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  font-variant-numeric: tabular-nums;
}
.day-strip__day.today > b {
  box-shadow: inset 0 0 0 1.5px var(--ink-4);
}
.day-strip__day[aria-pressed='true'] > b {
  background: var(--ink);
  color: var(--bg);
  box-shadow: none;
}
.day-strip__day.busy::after {
  content: '';
  position: absolute;
  bottom: 1px;
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: var(--ink-3);
}
</style>
