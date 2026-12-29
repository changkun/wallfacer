<script setup lang="ts">
// An entry in the agenda: when, what, and that something happens then. On a phone it is the
// start and the name in full; the rest is in the open event.
import { computed } from 'vue';
import { addDays } from '../lib/days';
import { time, times } from '../lib/format';
import { timesText } from '../routines/schedule';
import AppIcon from '../ui/AppIcon.vue';
import { coversDay, callIsOn, type Entry } from './entries';

const props = defineProps<{ entry: Entry; day: number; now: number; chosen?: boolean; /** Only the start and the name. */ short?: boolean }>();
const emit = defineEmits<{ open: [HTMLElement] }>();

const whole = computed(() => coversDay(props.entry, props.day));
/** Of an event over midnight each day has its own part: "from 22:00", "until 01:00". */
const when = computed(() => {
  const { start, end } = props.entry;
  if (whole.value) return 'All day';
  if (props.short) return time(Math.max(start, props.day));
  if (start < props.day) return `until ${time(end)}`;
  if (end > addDays(props.day, 1)) return `from ${time(start)}`;
  return times(start, end);
});
const facts = computed(() => {
  const { event, task } = props.entry;
  if (props.short) return '';
  if (!task) return event?.place && !/^https?:/.test(event.place) ? event.place : '';
  if (task.kind !== 'routine') return 'Task starts';
  // At a time of day the time is there already.
  return props.entry.allDay ? timesText(task) : '';
});
/** What agents do at an event, as small marks. */
const planned = computed(() => {
  const { prepare, notes, write_up, task } = props.entry.event?.plan ?? {};
  return [
    (prepare || notes || write_up) && { icon: 'notes', says: 'Notes' } as const,
    task && { icon: 'play', says: 'Starts a task' } as const,
  ].filter((mark) => !!mark);
});
const over = computed(() => props.entry.end <= props.now && !whole.value);
</script>

<template>
  <li class="agenda-row" :class="{ over, chosen, short }">
    <button type="button" class="agenda-row__open" :aria-current="chosen || undefined" @click="emit('open', $event.currentTarget as HTMLElement)">
      <span class="agenda-row__time">{{ when }}</span>
      <span v-if="entry.task?.kind === 'routine'" class="agenda-row__mark" role="img" aria-label="Routine" title="Routine"><AppIcon name="routines" :size="13" /></span>
      <span v-else-if="entry.task" class="agenda-row__mark" role="img" aria-label="Task" title="Task"><AppIcon name="play" :size="13" /></span>
      <span v-else class="agenda-row__dot" :style="{ '--of': entry.color }" />
      <span class="agenda-row__what">
        <span class="agenda-row__title">{{ entry.title }}</span>
        <span v-if="facts" class="agenda-row__facts">{{ facts }}</span>
      </span>
      <span v-if="planned.length" class="agenda-row__planned">
        <span v-for="{ icon, says } in planned" :key="icon" role="img" :aria-label="says" :title="says"><AppIcon :name="icon" :size="13" /></span>
      </span>
    </button>
    <a v-if="callIsOn(entry, now)" class="btn quiet lead" :href="entry.event!.call" target="_blank" rel="noopener noreferrer"><AppIcon name="call" :size="13" /> Join</a>
  </li>
</template>

<style scoped>
.agenda-row {
  display: flex;
  align-items: center;
  gap: 8px;
  border-radius: var(--r-sm);
}
.agenda-row:hover {
  background: var(--bg-hover);
}
.agenda-row.chosen {
  background: var(--bg-active);
}
.agenda-row__open {
  flex: 1;
  display: grid;
  grid-template-columns: var(--agenda-time) 13px 1fr auto;
  align-items: center;
  gap: 10px;
  min-width: 0;
  min-height: var(--touch);
  padding: 7px 10px;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.agenda-row__time {
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  color: var(--ink-2);
}
.agenda-row__mark {
  display: flex;
  color: var(--ink-3);
}
.agenda-row__dot {
  justify-self: center;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--of);
}
.agenda-row__what {
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.agenda-row__title,
.agenda-row__facts {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agenda-row__title {
  flex: 0 1 auto;
  font-size: var(--fs-base);
}
.agenda-row.short .agenda-row__title {
  overflow-wrap: anywhere;
  white-space: normal;
}
/* The title goes before the place, which is cut first. */
.agenda-row__facts {
  flex: 0 9999 auto;
  min-width: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.agenda-row__planned {
  display: flex;
  gap: 8px;
  color: var(--ink-3);
}
.agenda-row.over :is(.agenda-row__title, .agenda-row__time) {
  color: var(--ink-3);
}
.agenda-row.over .agenda-row__dot {
  opacity: 0.45;
}
</style>
