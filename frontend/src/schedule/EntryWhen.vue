<script setup lang="ts">
// The day and the times of an entry, in one line. A task has only a start, and a routine only
// the time of day.
import { computed } from 'vue';
import { date } from '../lib/format';
import { endOf, endsLater, startingAt, type EntryForm, type Start } from './entryForm';
import { NO_REMINDER, usualReminder } from './reminders';

const form = defineModel<EntryForm>({ required: true });
defineProps<{ /** The calendar that it is from repeats it in a way that cannot be changed here. */ fixed?: boolean }>();

const task = computed(() => form.value.kind === 'task');
/** It has no first day: the first run is on the next of its days. */
const routine = computed(() => task.value && form.value.again);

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
  <div class="entry-when">
    <input v-if="!routine" :value="form.day" type="date" class="field" :aria-label="form.again ? 'First day' : 'Day'" :disabled="fixed" @input="begin({ day: valueOf($event) })">
    <span v-if="!form.allDay || task" class="entry-when__times">
      <input :value="form.from" type="time" class="field" :aria-label="task ? 'Time' : 'From'" @input="begin({ from: valueOf($event) })">
      <template v-if="!task">to <input v-model="form.to" type="time" class="field" aria-label="To"></template>
    </span>
    <span v-else-if="!form.again" class="entry-when__times">to <input v-model="form.lastDay" type="date" class="field" aria-label="Last day" :min="form.day"></span>
    <span v-if="endsLater(form) && !task">on {{ date(endOf(form)) }}</span>
    <label v-if="!task" class="entry-when__check"><input type="checkbox" :checked="form.allDay" :disabled="fixed" @change="setAllDay(($event.target as HTMLInputElement).checked)"> <span>All day</span></label>
    <p v-if="fixed" class="entry-when__note">Change the date in the calendar it is from</p>
  </div>
</template>

<style scoped>
.entry-when {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  color: var(--ink-2);
}
.entry-when :is(input[type='date'], input[type='time']) {
  width: auto;
}
/* A time does not stay behind without the other one. */
.entry-when__times,
.entry-when__check {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.entry-when__check {
  min-height: var(--touch);
}
.entry-when__check > input {
  margin: 0;
}
.entry-when__note {
  flex: 1 0 100%;
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
</style>
