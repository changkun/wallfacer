<script setup lang="ts">
// A week: a column for each day, with the hours from top to bottom. A press on a
// free hour begins a new entry there.
import { computed, onMounted, ref, watch } from 'vue';
import { addDays, startOfDay } from '../lib/days';
import { time, weekday } from '../lib/format';
import AppIcon from '../ui/AppIcon.vue';
import { coversDay, onDay, placed, type Entry } from './entries';

const props = defineProps<{ entries: Entry[]; from: number; now: number; chosen: string }>();
const emit = defineEmits<{ open: [Entry]; begin: [at: number] }>();

const HOUR_PX = 44;
const HOURS = Array.from({ length: 23 }, (_, i) => i + 1);
/** The first hour in sight on a day that is not today. */
const MORNING = 7;

const days = computed(() => Array.from({ length: 7 }, (_, i) => {
  const day = addDays(props.from, i);
  const all = onDay(props.entries, day);
  return { day, whole: all.filter((e) => coversDay(e, day)), timed: placed(all.filter((e) => !coversDay(e, day)), day) };
}));
const today = computed(() => startOfDay(props.now));
const hoursNow = computed(() => new Date(props.now).getHours() + new Date(props.now).getMinutes() / 60);

const label = (hour: number) => time(new Date(props.from).setHours(hour, 0, 0, 0));
const at = (hour: number) => ({ top: `${hour * HOUR_PX}px` });

const scroller = ref<HTMLElement | null>(null);
onMounted(() => {
  const here = days.value.some((d) => d.day === today.value) ? Math.max(0, hoursNow.value - 2) : MORNING;
  if (scroller.value) scroller.value.scrollTop = Math.min(here, MORNING + 5) * HOUR_PX;
  showChosen();
});
/** A search or a reminder can open an event at any hour, and on a narrow screen of any day. */
function showChosen() {
  scroller.value?.querySelector('.chosen')?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
}
watch(() => props.chosen, showChosen, { flush: 'post' });

/** The half hour that was pressed. */
function begin(e: MouseEvent, day: number) {
  if (e.target !== e.currentTarget) return;
  const half = Math.floor((e.offsetY / HOUR_PX) * 2);
  emit('begin', new Date(day).setHours(Math.floor(half / 2), (half % 2) * 30, 0, 0));
}
</script>

<template>
  <div ref="scroller" class="week">
    <div class="week__head">
      <span />
      <div v-for="{ day, whole } in days" :key="day" class="week__day" :class="{ today: day === today }">
        <span class="week__name">{{ weekday(new Date(day).getDay()) }} <b>{{ new Date(day).getDate() }}</b></span>
        <button
          v-for="e in whole" :key="e.key" type="button" class="week__whole" :class="{ chosen: e.key === chosen }" :style="{ '--of': e.color }"
          :title="e.title" @click="emit('open', e)"
        >{{ e.title }}</button>
      </div>
    </div>
    <div class="week__hours" :style="{ height: `${24 * HOUR_PX}px`, '--hour': `${HOUR_PX}px` }">
      <div class="week__clock" aria-hidden="true"><span v-for="h in HOURS" :key="h" :style="at(h)">{{ label(h) }}</span></div>
      <div v-for="{ day, timed } in days" :key="day" class="week__column" @click="begin($event, day)">
        <button
          v-for="p in timed" :key="p.entry.key" type="button" class="week__entry" :class="{ chosen: p.entry.key === chosen, over: p.entry.end <= now, task: p.entry.task }"
          :style="{
            '--of': p.entry.color, top: `${p.from * HOUR_PX}px`, height: `${(p.to - p.from) * HOUR_PX - 2}px`,
            left: `${(p.column / p.columns) * 100}%`, width: `calc(${100 / p.columns}% - 2px)`,
          }"
          :title="`${time(p.entry.start)} ${p.entry.title}`" @click="emit('open', p.entry)"
        >
          <span class="week__title"><AppIcon v-if="p.entry.task" :name="p.entry.task.kind === 'routine' ? 'routines' : 'play'" :size="11" /> {{ p.entry.title }}</span>
          <span v-if="p.to - p.from >= 0.75" class="week__time">{{ time(p.entry.start) }}</span>
        </button>
        <span v-if="day === today" class="week__now" :style="at(hoursNow)" aria-hidden="true" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.week {
  height: max(360px, calc(100vh - 272px));
  overflow: auto;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.week__head,
.week__hours {
  display: grid;
  grid-template-columns: 66px repeat(7, minmax(92px, 1fr));
  min-width: max-content;
}
.week__head {
  position: sticky;
  top: 0;
  z-index: 2;
  border-bottom: 1px solid var(--rule);
  background: var(--bg-card);
}
.week__day {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  padding: 6px 3px 4px;
}
.week__name {
  padding: 0 5px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.week__name > b {
  font-weight: var(--fw-medium);
  color: var(--ink);
}
.week__day.today .week__name,
.week__day.today b {
  color: var(--accent);
}
/* The names of the days stay over the hours. */
.week__entry {
  scroll-margin: 88px 12px 24px 72px;
}
.week__whole,
.week__entry {
  overflow: hidden;
  padding: 1px 5px;
  border: none;
  border-radius: var(--r-sm);
  background: color-mix(in srgb, var(--of) 16%, var(--bg-card));
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-sm);
  line-height: 1.4;
  text-align: left;
  cursor: pointer;
}
.week__whole {
  text-overflow: ellipsis;
  white-space: nowrap;
}
.week__hours {
  position: relative;
  background-image: linear-gradient(to bottom, var(--rule) 1px, transparent 1px);
  background-size: 100% var(--hour);
  background-position-y: -1px;
}
.week__clock {
  position: relative;
  background: var(--bg-card);
}
.week__clock > span {
  position: absolute;
  right: 6px;
  transform: translateY(-50%);
  font-size: var(--fs-10);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
  color: var(--ink-3);
}
.week__column {
  position: relative;
  border-left: 1px solid var(--rule);
}
.week__entry {
  position: absolute;
  display: flex;
  flex-direction: column;
  border-left: 3px solid var(--of);
}
.week__entry.task {
  border-left-color: var(--ink-4);
  background: var(--bg-sunk);
}
.week__entry.over {
  opacity: 0.7;
}
.week__entry:is(:hover, .chosen),
.week__whole:is(:hover, .chosen) {
  background: color-mix(in srgb, var(--of) 28%, var(--bg-card));
}
.week__entry.task:is(:hover, .chosen) {
  background: var(--bg-deep);
}
.week__title :deep(svg) {
  display: inline;
  vertical-align: -1px;
}
.week__title {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.week__time {
  font-size: var(--fs-10);
  color: var(--ink-2);
}
.week__now {
  position: absolute;
  left: 0;
  right: 0;
  height: 2px;
  margin-top: -1px;
  background: var(--accent);
  pointer-events: none;
}
</style>
