<script setup lang="ts">
// An entry in the agenda: when, what, and that something happens then. On a phone it is the
// start and the name in full; the rest is in the open event.
import { computed } from 'vue';
import { addDays } from '../lib/days';
import { t } from '../i18n';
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
  if (whole.value) return t('All day');
  if (props.short) return time(Math.max(start, props.day));
  if (start < props.day) return t('until {0}', { as: 'time' }, time(end));
  if (end > addDays(props.day, 1)) return t('from {0}', { as: 'time' }, time(start));
  return times(start, end);
});
const facts = computed(() => {
  const { event, task } = props.entry;
  if (props.short) return '';
  if (!task) return event?.place && !/^https?:/.test(event.place) ? event.place : '';
  if (task.kind !== 'routine') return t('Task starts');
  // At a time of day the time is there already.
  return props.entry.allDay ? timesText(task) : '';
});
/** What agents do at an event, as small marks. */
const planned = computed(() => {
  const { prepare, notes, write_up, task } = props.entry.event?.plan ?? {};
  return [
    (prepare || notes || write_up) && { icon: 'notes', says: t('Notes') } as const,
    task && { icon: 'play', says: t('Starts a task') } as const,
  ].filter((mark) => !!mark);
});
const over = computed(() => props.entry.end <= props.now && !whole.value);
</script>

<template>
  <li class="agenda-row" :class="{ over, chosen, short }">
    <button type="button" class="list-row" :aria-current="chosen || undefined" @click="emit('open', $event.currentTarget as HTMLElement)">
      <span class="agenda-row__time">{{ when }}</span>
      <span v-if="entry.task?.kind === 'routine'" class="agenda-row__mark" role="img" aria-label="Routine" title="Routine"><AppIcon name="routines" :size="14" /></span>
      <span v-else-if="entry.task" class="agenda-row__mark" role="img" aria-label="Task" title="Task"><AppIcon name="play" :size="14" /></span>
      <span v-else class="agenda-row__mark"><span class="agenda-row__dot" :style="{ '--of': entry.color }" /></span>
      <span class="agenda-row__what chosen-words">
        <span class="list-row__name">{{ entry.title }}</span>
        <span v-if="facts" class="list-row__beside">{{ facts }}</span>
        <span v-for="{ icon, says } in planned" :key="icon" class="agenda-row__planned" role="img" :aria-label="says" :title="says"><AppIcon :name="icon" :size="14" /></span>
      </span>
    </button>
    <a v-if="callIsOn(entry, now)" class="btn quiet lead" :href="entry.event!.call" target="_blank" rel="noopener noreferrer"><AppIcon name="call" :size="14" /> Join</a>
  </li>
</template>

<style scoped>
.agenda-row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.agenda-row__time {
  flex: none;
  width: var(--agenda-time);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  color: var(--ink-3);
}
.agenda-row__mark {
  flex: none;
  display: grid;
  place-items: center;
  width: 16px;
  color: var(--ink-3);
}
.agenda-row__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--of);
}
.agenda-row__what {
  display: flex;
  align-items: center;
  gap: var(--gap-inline);
  min-width: 0;
}
/* A name of two lines has the time and the mark beside the first one. */
.agenda-row.short > .list-row {
  align-items: flex-start;
}
.agenda-row.short :is(.agenda-row__time, .list-row__name) {
  padding-block: 10px;
  line-height: 24px;
}
.agenda-row.short .agenda-row__what {
  align-items: flex-start;
}
.agenda-row.short :is(.agenda-row__mark, .agenda-row__planned) {
  align-items: center;
  height: 44px;
}
.agenda-row.short .list-row__name {
  overflow-wrap: anywhere;
  white-space: normal;
}
.agenda-row__planned {
  flex: none;
  display: flex;
  color: var(--ink-3);
}
.agenda-row.over .list-row__name {
  color: var(--ink-3);
}
.agenda-row.over .agenda-row__dot {
  opacity: 0.45;
}
</style>
