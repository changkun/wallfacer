<script setup lang="ts">
// An entry in the agenda: when, what, and that something happens then.
import { computed } from 'vue';
import { time } from '../lib/format';
import { timesText } from '../routines/schedule';
import AppIcon from '../ui/AppIcon.vue';
import { coversDay, callIsOn, type Entry } from './entries';

const props = defineProps<{ entry: Entry; day: number; now: number; chosen?: boolean }>();
const emit = defineEmits<{ open: [] }>();

const whole = computed(() => coversDay(props.entry, props.day));
const from = computed(() => (whole.value ? 'All day' : props.entry.start < props.day ? `until ${time(props.entry.end)}` : time(props.entry.start)));
const until = computed(() => (whole.value || props.entry.end === props.entry.start || props.entry.start < props.day ? '' : time(props.entry.end)));
const facts = computed(() => {
  const { event, task } = props.entry;
  if (!task) return event?.place && !/^https?:/.test(event.place) ? event.place : '';
  if (task.kind !== 'routine') return 'The task starts';
  // At a time of day the time is there already.
  return props.entry.allDay ? timesText(task) : '';
});
/** What happens at an event, as small marks. */
const planned = computed(() => {
  const { remind, prepare, notes, write_up, task } = props.entry.event?.plan ?? {};
  return [
    remind !== undefined && { icon: 'bell', says: 'You are reminded' } as const,
    (prepare || notes || write_up) && { icon: 'notes', says: 'Something is written for it' } as const,
    task && { icon: 'play', says: 'A task starts' } as const,
  ].filter((mark) => !!mark);
});
const over = computed(() => props.entry.end <= props.now && !whole.value);
</script>

<template>
  <li class="agenda-row" :class="{ over, chosen }">
    <button type="button" class="agenda-row__open" :aria-current="chosen || undefined" @click="emit('open')">
      <span class="agenda-row__time"><span>{{ from }}</span><span v-if="until" class="agenda-row__until">{{ until }}</span></span>
      <span v-if="entry.task?.kind === 'routine'" class="agenda-row__mark" role="img" aria-label="Routine" title="Routine"><AppIcon name="routines" :size="13" /></span>
      <AppIcon v-else-if="entry.task" class="agenda-row__mark" name="play" :size="13" />
      <span v-else class="agenda-row__dot" :style="{ '--of': entry.color }" />
      <span class="agenda-row__what">
        <span class="agenda-row__title">{{ entry.title }}</span>
        <span v-if="facts" class="agenda-row__facts">{{ facts }}</span>
      </span>
      <span v-if="planned.length" class="agenda-row__planned">
        <span v-for="{ icon, says } in planned" :key="icon" role="img" :aria-label="says" :title="says"><AppIcon :name="icon" :size="13" /></span>
      </span>
    </button>
    <a v-if="callIsOn(entry, now)" class="btn quiet" :href="entry.event!.call" target="_blank" rel="noopener noreferrer"><AppIcon name="call" :size="13" /> Join</a>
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
  grid-template-columns: 72px 13px 1fr auto;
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
  display: flex;
  flex-direction: column;
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  line-height: 1.35;
  color: var(--ink-2);
}
.agenda-row__until {
  color: var(--ink-3);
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
  flex-direction: column;
  min-width: 0;
}
.agenda-row__title,
.agenda-row__facts {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.agenda-row__title {
  font-size: var(--fs-base);
}
.agenda-row__facts {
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
