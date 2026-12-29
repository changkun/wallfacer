<script setup lang="ts">
// The next days one under the other, each with what takes place on it. Days without
// anything are left out; today is always there, with a line at the present time.
import { computed } from 'vue';
import { addDays, startOfDay } from '../lib/days';
import { date, dayName, time } from '../lib/format';
import { PHONE, useMedia } from '../lib/useSize';
import ListHead from '../ui/ListHead.vue';
import AgendaRow from './AgendaRow.vue';
import { onDay, type Entry } from './entries';

const props = defineProps<{ entries: Entry[]; from: number; to: number; now: number; chosen: string }>();
const emit = defineEmits<{ open: [Entry, HTMLElement] }>();

const phone = useMedia(PHONE);
const today = computed(() => startOfDay(props.now));
const days = computed(() => {
  const all: { day: number; entries: Entry[] }[] = [];
  for (let day = props.from; day < props.to; day = addDays(day, 1)) {
    const entries = onDay(props.entries, day);
    if (entries.length || day === today.value) all.push({ day, entries });
  }
  return all;
});
/** How many entries of today are above the line. */
const before = (entries: Entry[]) => entries.filter((e) => e.allDay || e.start <= props.now).length;
</script>

<template>
  <section v-for="{ day, entries: list } in days" :key="day" class="agenda-day">
    <!-- The next days need no year. -->
    <ListHead class="agenda-day__name" :name="dayName(day, now)" :note="date(day, day)" />
    <ul v-if="list.length" class="list-rows">
      <template v-for="(entry, i) in list" :key="entry.key">
        <li v-if="day === today && i === before(list)" class="agenda-day__now" aria-hidden="true"><span>{{ time(now) }}</span></li>
        <AgendaRow :entry="entry" :day="day" :now="now" :chosen="entry.key === chosen" :short="phone" @open="emit('open', entry, $event)" />
      </template>
      <li v-if="day === today && before(list) === list.length" class="agenda-day__now" aria-hidden="true"><span>{{ time(now) }}</span></li>
    </ul>
    <p v-else class="list-none">No events today.</p>
  </section>
</template>

<style scoped>
.agenda-day {
  --agenda-time: 144px; /* 11:00 AM – 12:00 PM */
  margin-bottom: 20px;
}
.agenda-day__name {
  min-height: var(--h-control);
}
.agenda-day__now {
  display: flex;
  align-items: center;
  gap: var(--gap-inline);
  height: 20px;
  padding: 0 var(--row-reach);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  color: var(--accent);
}
.agenda-day__now > span {
  flex: none;
  width: var(--agenda-time);
}
.agenda-day__now::after {
  content: '';
  flex: 1;
  height: 1px;
  background: var(--accent);
  opacity: 0.6;
}
/* Only the start is there. */
@media (max-width: 860px) {
  .agenda-day {
    --agenda-time: 72px;
  }
}
</style>
