<script setup lang="ts">
// Some days of the week, or one: a column for each, with the hours from top to bottom. All
// of it is in sight: the hours are those in which something takes place, and share
// the height that there is. A press on a free hour begins a new entry there.
//
// An event has a grey ground and the color of its calendar as a dot. What only begins, as a
// run of a routine, is a mark at the edge of its day.
import { computed, ref } from 'vue';
import { addDays, startOfDay } from '../lib/days';
import { time, weekday } from '../lib/format';
import { useSize } from '../lib/useSize';
import { clock, coversDay, hoursOf, marksOf, onDay, placed, type Entry } from './entries';
import AppIcon from '../ui/AppIcon.vue';
import WeekMark from './WeekMark.vue';

const props = defineProps<{ entries: Entry[]; from: number; span: number; now: number; chosen: string }>();
const emit = defineEmits<{ open: [Entry, HTMLElement]; begin: [at: number] }>();

/** The height of a line of text, below which no entry goes. */
const LINE = 18;
/** The height of a mark, with the space to the next one. */
const MARK = 26;
/** Where the browser says no height, as in a test. */
const USUAL_HOUR = 44;
/** More than so many whole days on one day are folded. */
const MOST_WHOLE = 3;

const today = computed(() => startOfDay(props.now));
const days = computed(() => Array.from({ length: props.span }, (_, i) => {
  const day = addDays(props.from, i);
  const all = onDay(props.entries, day);
  const [whole, timed] = [all.filter((e) => coversDay(e, day)), all.filter((e) => !coversDay(e, day))];
  return { day, whole: whole.filter((e) => !e.task), often: whole.filter((e) => e.task), timed };
}));
const hours = computed(() => hoursOf(days.value, days.value.some((d) => d.day === today.value) ? props.now : undefined));
const count = computed(() => hours.value[1] - hours.value[0]);

const grid = ref<HTMLElement | null>(null);
const size = useSize(grid);
const hourHeight = computed(() => size.height / count.value || USUAL_HOUR);
const columns = computed(() => days.value.map(({ day, timed }) => ({
  day,
  events: placed(timed.filter((e) => !e.task), day, LINE / hourHeight.value, hours.value[1]),
  marks: marksOf(timed.filter((e) => e.task), day, MARK / hourHeight.value),
})));
/** How many lines of text an entry has room for. */
const linesIn = (p: { from: number; to: number }) => Math.floor(((p.to - p.from) * hourHeight.value) / LINE);

const label = (hour: number) => time(new Date(props.from).setHours(hour, 0, 0, 0));
const share = (n: number) => `${(n / count.value) * 100}%`;
const at = (hour: number) => ({ top: share(hour - hours.value[0]) });

const unfolded = ref(false);
const shownOf = (whole: Entry[]) => (unfolded.value || whole.length <= MOST_WHOLE ? whole : whole.slice(0, MOST_WHOLE - 1));
const isFolded = (whole: Entry[]) => whole.some((e) => e.key === props.chosen) && !shownOf(whole).some((e) => e.key === props.chosen);

const press = (e: MouseEvent, entry: Entry) => emit('open', entry, e.currentTarget as HTMLElement);

/** The half hour that was pressed. */
function begin(e: MouseEvent, day: number) {
  const column = e.currentTarget as HTMLElement;
  if (e.target !== column) return;
  const half = Math.floor((hours.value[0] + (e.offsetY / column.clientHeight) * count.value) * 2);
  emit('begin', new Date(day).setHours(Math.floor(half / 2), (half % 2) * 30, 0, 0));
}
</script>

<template>
  <div class="week" :class="{ 'week--one': span === 1 }" :style="{ '--days': span, '--hours': count }">
    <div v-if="span > 1 || days[0].whole.length || days[0].often.length" class="week__head">
      <span />
      <div v-for="{ day, whole, often } in days" :key="day" class="week__day" :class="{ today: day === today }">
        <div v-if="span > 1 || often.length" class="week__line">
          <span v-if="span > 1" class="week__name">{{ weekday(new Date(day).getDay()) }} <b>{{ new Date(day).getDate() }}</b></span>
          <WeekMark v-if="often.length" :entries="often" @open="(entry, el) => emit('open', entry, el)" />
        </div>
        <button v-for="e in shownOf(whole)" :key="e.key" type="button" class="week__whole" :class="{ chosen: e.key === chosen }" :style="{ '--of': e.color }" :title="e.title" @click="press($event, e)">{{ e.title }}</button>
        <button v-if="whole.length > MOST_WHOLE" type="button" class="week__fold" :class="{ chosen: isFolded(whole) }" :aria-expanded="unfolded" @click="unfolded = !unfolded">
          {{ unfolded ? 'Show fewer' : `${whole.length - MOST_WHOLE + 1} more` }} <AppIcon :name="unfolded ? 'chevron-down' : 'chevron-right'" :size="11" />
        </button>
      </div>
    </div>
    <div ref="grid" class="week__hours">
      <div class="week__clock" aria-hidden="true"><span v-for="i in count" :key="i" :style="at(hours[0] + i - 1)">{{ label(hours[0] + i - 1) }}</span></div>
      <div v-for="{ day, events, marks } in columns" :key="day" class="week__column" :style="{ '--edge': marks.length ? 'var(--mark)' : '0px' }" @click="begin($event, day)">
        <!-- Under the entries, whose names it would cross out. Its dot is over them. -->
        <span v-if="day === today" class="week__now" :style="at(clock(now))" aria-hidden="true" />
        <button
          v-for="p in events" :key="p.entry.key" type="button" class="week__entry" :class="{ chosen: p.entry.key === chosen, over: p.entry.end <= now, low: linesIn(p) < 2 }"
          :style="{
            '--of': p.entry.color, ...at(p.from), height: `calc(${share(p.to - p.from)} - 1px)`,
            left: `calc((100% - var(--edge)) * ${p.column / p.columns})`, width: `calc((100% - var(--edge)) / ${p.columns} - 2px)`,
          }"
          :title="`${time(p.entry.start)} ${p.entry.title}`" @click="press($event, p.entry)"
        >
          <span class="week__title" :class="{ 'week__title--one': linesIn(p) <= 2 }" :style="{ '--lines': linesIn(p) - 1 }">{{ p.entry.title }}</span>
          <span v-if="linesIn(p) >= 2" class="week__time">{{ time(p.entry.start) }}</span>
        </button>
        <WeekMark
          v-for="m in marks" :key="m.from" class="week__mark" :entries="m.entries" :over="m.entries.every((e) => e.end <= now)" :style="{ '--at': share(m.from - hours[0]) }"
          @open="(entry, el) => emit('open', entry, el)"
        />
        <span v-if="day === today" class="week__dot" :style="at(clock(now))" aria-hidden="true" />
      </div>
    </div>
  </div>
</template>

<style scoped>
.week {
  --mark: 26px; /* what one takes from the width of its day */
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
.week--one :is(.week__head, .week__hours) {
  grid-template-columns: 58px minmax(0, 1fr);
}
.week__line {
  display: flex;
  align-items: center;
  justify-content: space-between;
}
.week__name {
  padding: 0 5px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.week__name > b {
  font-weight: var(--fw-medium);
  color: var(--ink);
  display: inline-grid;
  place-items: center;
  width: 22px;
  height: 22px;
}
.week__day.today .week__name {
  color: var(--ink);
}
.week__day.today b {
  border-radius: 50%;
  background: var(--accent);
  color: var(--bg);
}
.week__whole,
.week__entry,
.week__fold {
  min-width: 0;
  overflow: hidden;
  padding: 0 5px;
  border: none;
  border-radius: var(--r-sm);
  background: color-mix(in srgb, var(--ink) 8%, var(--bg-card));
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-sm);
  line-height: 17px;
  text-align: left;
  cursor: pointer;
}
/* The calendar it is in. */
.week__whole::before,
.week__title::before {
  content: '';
  display: inline-block;
  width: 7px;
  height: 7px;
  margin-right: 5px;
  border-radius: 50%;
  background: var(--of);
  vertical-align: 1px;
}
.week__fold {
  background: none;
  color: var(--ink-3);
}
.week__fold:hover {
  background: var(--bg-hover);
}
.week__fold:hover,
.week__fold.chosen {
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
  font-size: var(--fs-xs);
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
/* Its one line is in the middle. */
.week__entry.low {
  justify-content: center;
}
.week__entry.over {
  background: color-mix(in srgb, var(--ink) 4%, var(--bg-card));
  color: var(--ink-3);
}
:is(.week__entry, .week__whole):hover {
  background: color-mix(in srgb, var(--ink) 13%, var(--bg-card));
  color: var(--ink);
}
:is(.week__entry, .week__whole).chosen {
  background: color-mix(in srgb, var(--ink) 18%, var(--bg-card));
  color: var(--ink);
}
.week__whole,
.week__time {
  flex: none;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* A name goes on in the lines that its entry has. */
.week__title {
  display: -webkit-box;
  flex: none;
  overflow: hidden;
  overflow-wrap: break-word;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: var(--lines);
}
/* A word that does not fit goes to the next line, which leaves nothing but the dots of the first. */
.week__title--one {
  display: block;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.week__time {
  font-size: var(--fs-xs);
  line-height: 14px;
}
.week__mark {
  position: absolute;
  top: clamp(0px, var(--at) - 12px, 100% - 24px);
  right: 1px;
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
.week__dot {
  position: absolute;
  left: -4px;
  width: 8px;
  height: 8px;
  margin-top: -4px;
  border-radius: 50%;
  background: var(--accent);
  pointer-events: none;
}
/* For a finger. */
@media (max-width: 860px) {
  .week {
    --mark: 36px;
  }
  .week__whole,
  .week__fold {
    padding-block: 5px;
  }
}
</style>
