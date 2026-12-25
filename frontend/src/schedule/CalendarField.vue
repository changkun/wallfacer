<script setup lang="ts">
// Into which calendar an event goes. There is nothing to choose, and nothing is
// shown, while only the own one can be written to.
import { computed } from 'vue';
import type { Calendar } from '../api/types';
import { addDays, startOfDay } from '../lib/days';
import AppSelect from '../ui/AppSelect.vue';
import { rememberCalendar, writable } from './changes';
import { OWN } from './entries';

const props = defineProps<{
  calendars: Calendar[];
  /** The day of the event, as in "2026-12-25". */
  day: string;
}>();
const calendar = defineModel<string>({ required: true });

/** How many days ahead connected calendars are read. */
const READ_AHEAD = 60;

const choices = computed(() => writable(props.calendars).map((c) => ({
  value: c.id, label: c.name, hint: c.id === OWN ? 'Only on this computer' : c.account && c.account !== c.name ? c.account : undefined,
})));
const later = computed(() => calendar.value !== OWN && new Date(`${props.day}T00:00`).getTime() > addDays(startOfDay(Date.now()), READ_AHEAD));

function choose(id: string) {
  calendar.value = id;
  rememberCalendar(id);
}
</script>

<template>
  <div v-if="choices.length > 1" class="calendar-field">
    <span class="calendar-field__label">Calendar</span>
    <AppSelect :model-value="calendar" :options="choices" aria-label="Calendar" small @update:model-value="choose" />
    <p v-if="later" class="calendar-field__note">The schedule shows it from {{ READ_AHEAD }} days before.</p>
  </div>
</template>

<style scoped>
.calendar-field {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
.calendar-field__label {
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-2);
}
.calendar-field__note {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
