<script setup lang="ts">
// Some days of the week: a column for each, with the hours from top to bottom. All
// of it is in sight: the hours are those in which something takes place, and share
// the height that there is. A press on a free hour begins a new entry there. What is
// open lies beside its entry, so that no day moves or shrinks for it.
import { computed, onMounted, onUpdated, ref } from 'vue';
import { addDays, startOfDay } from '../lib/days';
import { time, weekday } from '../lib/format';
import { useSize } from '../lib/useSize';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import { usePlace } from '../ui/place';
import { clock, coversDay, hoursOf, onDay, placed, type Entry } from './entries';

const props = defineProps<{ entries: Entry[]; from: number; span: number; now: number; chosen: string }>();
const emit = defineEmits<{ open: [Entry]; begin: [at: number]; close: [] }>();
defineSlots<{ default(): unknown }>();

/** The height of a line of text, below which no entry goes. */
const LINE = 18;
/** Where the browser says no height, as in a test. */
const USUAL_HOUR = 44;
/** More than so many whole days on one day are folded. */
const MOST_WHOLE = 3;

const today = computed(() => startOfDay(props.now));
const days = computed(() => Array.from({ length: props.span }, (_, i) => {
  const day = addDays(props.from, i);
  const all = onDay(props.entries, day);
  return { day, whole: all.filter((e) => coversDay(e, day)), timed: all.filter((e) => !coversDay(e, day)) };
}));
const hours = computed(() => hoursOf(days.value, days.value.some((d) => d.day === today.value) ? props.now : undefined));
const count = computed(() => hours.value[1] - hours.value[0]);

const grid = ref<HTMLElement | null>(null);
const size = useSize(grid);
const hourHeight = computed(() => size.height / count.value || USUAL_HOUR);
const columns = computed(() => days.value.map(({ day, timed }) => ({ day, timed: placed(timed, day, LINE / hourHeight.value, hours.value[1]) })));

const label = (hour: number) => time(new Date(props.from).setHours(hour, 0, 0, 0));
const share = (n: number) => `${(n / count.value) * 100}%`;
const at = (hour: number) => ({ top: share(hour - hours.value[0]) });

const unfolded = ref(false);
const shownOf = (whole: Entry[]) => (unfolded.value || whole.length <= MOST_WHOLE ? whole : whole.slice(0, MOST_WHOLE - 1));
const isFolded = (whole: Entry[]) => whole.some((e) => e.key === props.chosen) && !shownOf(whole).some((e) => e.key === props.chosen);

const week = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
/** The open entry on the page. One of several days is there more than once. */
const anchor = ref<HTMLElement | null>(null);
let pressed: EventTarget | null = null;
function press(e: MouseEvent, entry: Entry) {
  pressed = e.currentTarget;
  emit('open', entry);
}
function findAnchor() {
  const all = [...week.value!.querySelectorAll<HTMLElement>('.chosen')];
  anchor.value = all.find((el) => el === pressed) ?? all[0] ?? null;
}
onMounted(findAnchor);
onUpdated(findAnchor);
const style = usePlace(anchor, panel, () => !!props.chosen, { beside: true });
useLayer(panel, () => !!props.chosen, { modal: false, anchor: week, close: () => emit('close') });

/** The half hour that was pressed. */
function begin(e: MouseEvent, day: number) {
  const column = e.currentTarget as HTMLElement;
  if (e.target !== column) return;
  const half = Math.floor((hours.value[0] + (e.offsetY / column.clientHeight) * count.value) * 2);
  emit('begin', new Date(day).setHours(Math.floor(half / 2), (half % 2) * 30, 0, 0));
}
</script>

<template>
  <div ref="week" class="week" :style="{ '--days': span, '--hours': count }">
    <div class="week__head">
      <span />
      <div v-for="{ day, whole } in days" :key="day" class="week__day" :class="{ today: day === today }">
        <span class="week__name">{{ weekday(new Date(day).getDay()) }} <b>{{ new Date(day).getDate() }}</b></span>
        <button
          v-for="e in shownOf(whole)" :key="e.key" type="button" class="week__whole" :class="{ chosen: e.key === chosen, task: e.task }" :style="{ '--of': e.color }"
          :title="e.title" @click="press($event, e)"
        ><AppIcon v-if="e.task" name="routines" :size="11" /> {{ e.title }}</button>
        <button v-if="whole.length > MOST_WHOLE" type="button" class="week__fold" :class="{ chosen: isFolded(whole) }" :aria-expanded="unfolded" @click="unfolded = !unfolded">
          {{ unfolded ? 'Show fewer' : `${whole.length - MOST_WHOLE + 1} more` }}
        </button>
      </div>
    </div>
    <div ref="grid" class="week__hours">
      <div class="week__clock" aria-hidden="true"><span v-for="i in count" :key="i" :style="at(hours[0] + i - 1)">{{ label(hours[0] + i - 1) }}</span></div>
      <div v-for="{ day, timed } in columns" :key="day" class="week__column" @click="begin($event, day)">
        <button
          v-for="p in timed" :key="p.entry.key" type="button" class="week__entry" :class="{ chosen: p.entry.key === chosen, over: p.entry.end <= now, task: p.entry.task }"
          :style="{
            '--of': p.entry.color, ...at(p.from), height: `calc(${share(p.to - p.from)} - 1px)`,
            left: `${(p.column / p.columns) * 100}%`, width: `calc(${100 / p.columns}% - 2px)`,
          }"
          :title="`${time(p.entry.start)} ${p.entry.title}`" @click="press($event, p.entry)"
        >
          <span class="week__title"><AppIcon v-if="p.entry.task" :name="p.entry.task.kind === 'routine' ? 'routines' : 'play'" :size="11" /> {{ p.entry.title }}</span>
          <span v-if="(p.to - p.from) * hourHeight >= 2 * LINE" class="week__time">{{ time(p.entry.start) }}</span>
        </button>
        <span v-if="day === today" class="week__now" :style="at(clock(now))" aria-hidden="true" />
      </div>
    </div>
    <Teleport to="body">
      <div v-if="chosen" :key="chosen" ref="panel" class="week__open" :style="style"><slot /></div>
    </Teleport>
  </div>
</template>

<style scoped>
.week {
  flex: 1 0 auto;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-card);
}
.week__head,
.week__hours {
  display: grid;
  grid-template-columns: 62px repeat(var(--days), minmax(0, 1fr));
}
.week__head {
  border-bottom: 1px solid var(--rule);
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
.week__whole,
.week__entry,
.week__fold {
  min-width: 0;
  overflow: hidden;
  padding: 0 5px;
  border: none;
  border-radius: var(--r-sm);
  background: color-mix(in srgb, var(--of) 20%, var(--bg-card));
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-sm);
  line-height: 17px;
  text-align: left;
  cursor: pointer;
}
.week__fold {
  background: none;
  color: var(--ink-3);
}
.week__fold:is(:hover, .chosen) {
  background: var(--bg-hover);
  color: var(--ink);
}
.week__hours {
  flex: 1 0 auto;
  position: relative;
  min-height: calc(var(--hours) * 15px);
  background-image: linear-gradient(to bottom, var(--rule) 1px, transparent 1px);
  background-size: 100% calc(100% / var(--hours));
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
  line-height: 14px;
  white-space: nowrap;
  color: var(--ink-3);
}
.week__clock > span:first-child {
  transform: none;
}
.week__column {
  position: relative;
  border-left: 1px solid var(--rule);
}
.week__entry {
  position: absolute;
  display: flex;
  flex-direction: column;
}
:is(.week__entry, .week__whole).task {
  background: var(--bg-sunk);
}
.week__entry.over {
  background: color-mix(in srgb, var(--of) 9%, var(--bg-card));
  color: var(--ink-2);
}
:is(.week__entry, .week__whole):is(:hover, .chosen) {
  background: color-mix(in srgb, var(--of) 34%, var(--bg-card));
  color: var(--ink);
}
:is(.week__entry, .week__whole).task:is(:hover, .chosen) {
  background: var(--bg-deep);
}
:is(.week__title, .week__whole) :deep(svg) {
  display: inline;
  vertical-align: -1px;
}
.week__title,
.week__time,
.week__whole {
  flex: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.week__time {
  font-size: var(--fs-10);
  line-height: 14px;
}
.week__open {
  z-index: var(--z-layer);
  width: 320px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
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
