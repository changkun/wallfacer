<script setup lang="ts">
// The day and the times of an event: two rows of its sheet.
import { date } from '../lib/format';
import AppSwitch from '../ui/AppSwitch.vue';
import { endOf, endsLater, startingAt, type EntryForm, type Start } from './entryForm';
import { NO_REMINDER, usualReminder } from './reminders';

const form = defineModel<EntryForm>({ required: true });
defineProps<{ /** The calendar that it is from repeats it in a way that cannot be changed here. */ fixed?: boolean }>();

/** A field is empty while it is typed into. */
const last: Start = { day: form.value.day, from: form.value.from };
function begin(now: Partial<Start>) {
  form.value = startingAt(form.value, last, now);
  if (now.day) last.day = now.day;
  if (now.from) last.from = now.from;
}
function setAllDay(on: boolean) {
  form.value.allDay = on;
  form.value.remind = form.value.remind === NO_REMINDER ? NO_REMINDER : usualReminder(on);
}
const valueOf = (e: Event) => (e.target as HTMLInputElement).value;
</script>

<template>
  <div class="option entry-when">
    <span class="option__name" aria-hidden="true">Date</span>
    <input :value="form.day" type="date" class="field" :aria-label="form.again ? t('First day') : t('Day')" :disabled="fixed" @input="begin({ day: valueOf($event) })">
    <span class="entry-when__all">All day</span>
    <AppSwitch :on="form.allDay" label="All day" hide-label :disabled="fixed" @change="setAllDay($event)" />
  </div>
  <p v-if="fixed" class="entry-when__fixed">Change the date in the calendar it is from.</p>
  <div v-if="!form.allDay" class="option entry-when">
    <span class="option__name" aria-hidden="true">Time</span>
    <input :value="form.from" type="time" class="field" aria-label="From" @input="begin({ from: valueOf($event) })">
    <span>{{ t('to', { as: 'time' }) }}</span> <input v-model="form.to" type="time" class="field" :aria-label="t('To', { as: 'time' })">
    <span v-if="endsLater(form)">{{ date(endOf(form)) }}</span>
  </div>
  <div v-else-if="!form.again" class="option entry-when">
    <span class="option__name" aria-hidden="true">Until</span>
    <input v-model="form.lastDay" type="date" class="field" aria-label="Last day" :min="form.day">
  </div>
</template>

<style scoped>
.entry-when {
  gap: 8px;
}
.entry-when > .option__name {
  width: 108px;
}
.entry-when__fixed {
  margin: 0 8px 6px 124px;
  color: var(--ink-3);
}
.entry-when > input {
  flex: 0 1 auto;
  width: auto;
  min-width: 0;
}
.entry-when > span:not(.option__name) {
  color: var(--ink-3);
}
.entry-when > .entry-when__all {
  margin-left: auto;
  white-space: nowrap;
}
/* A press on the value opens the calendar or the clock of a phone, whose picture has no room there. */
@media (max-width: 860px) {
  .entry-when > input::-webkit-calendar-picker-indicator {
    display: none;
  }
}
/* On the smallest phones a date and two times are cut off beside the column of the names. */
@media (max-width: 360px) {
  .entry-when > .option__name {
    width: 56px;
  }
}
</style>
