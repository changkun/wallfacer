<script setup lang="ts">
// A bar for each day of a period. The value of a day shows on hover, and with
// the arrow keys; a screen reader gets the same numbers as a table. A bar can be made of
// parts, each in the color of the number that adds it up.
import { computed, ref } from 'vue';
import { useSize } from '../lib/useSize';
import { useBar } from '../ui/useBar';
import { barsOf, marksUpTo, type Bar, type Day, type Part } from './days';

const props = defineProps<{
  title: string;
  days: Day[];
  /** What the parts of a day are, from the bottom. */
  parts?: Part[];
  /** How a value is written, on the axis and at a bar. */
  format: (value: number) => string;
  /** What the values are, as the heading of their column in the table. */
  unit: string;
  /** Said in place of the bars when every day is zero. */
  none: string;
  whole?: boolean;
}>();

const chart = computed(() => barsOf(props.days));
const bars = computed(() => chart.value.bars);
const marks = computed(() => marksUpTo(Math.max(0, ...bars.value.map((b) => b.value)), props.whole));
const top = computed(() => marks.value.at(-1) || 1);
const empty = computed(() => bars.value.every((b) => !b.value));
const plot = ref<HTMLElement | null>(null);
const size = useSize(plot);
/** From one day that is written below to the next: the last one ends at its bar, so its whole width and half of the one before are between them. On a phone “12月31日” is 64 wide. */
const ROOM = 104;
/** Every how many bars a day is written, so that at most six are and none runs into another. */
const labelled = computed(() => Math.ceil(bars.value.length / Math.min(6, Math.max(1, Math.floor((size.width || Infinity) / ROOM)))));

/** The parts of a bar that are not nothing. */
const partsIn = (b: Bar) => (props.parts ?? []).flatMap((p, i) => (b.parts[i] ? [{ ...p, value: b.parts[i] }] : []));

const { at, shown, middle, onKey } = useBar(bars);
/** Above its bar, or with a line for each part beside it, on the side that has more room. */
const tipAt = computed(() => {
  if (!props.parts) return { left: `${middle.value}%`, transform: `translateX(-${middle.value}%)` };
  return middle.value < 50 ? { left: `calc(${middle.value}% + 18px)` } : { right: `calc(${100 - middle.value}% + 18px)` };
});
</script>

<template>
  <section class="group" :aria-label="title">
    <div class="group-head">
      <h2>{{ title }}</h2>
      <span v-if="chart.each > 1" class="chart-note">{{ tn(chart.each, '{0} day per bar', '{0} days per bar') }}</span>
    </div>
    <p v-if="empty" class="chart-none">{{ none }}</p>
    <div v-else class="chart">
      <div class="chart-axis" aria-hidden="true">
        <span v-for="m in marks" :key="m" :style="{ bottom: `${(m / top) * 100}%` }">{{ format(m) }}</span>
      </div>
      <div
        ref="plot" class="chart-plot" role="group" tabindex="0" :aria-label="t('{0}. Use the arrow keys to move.', title)"
        @keydown="onKey" @focus="at ??= bars.length - 1" @blur="at = null" @pointerleave="at = null"
      >
        <i v-for="m in marks" :key="m" class="chart-line" :style="{ bottom: `${(m / top) * 100}%` }" />
        <div v-for="(b, i) in bars" :key="b.label" class="chart-day" :class="{ on: i === at, last: i === bars.length - 1 }" @pointerenter="at = i">
          <div v-if="b.value" class="chart-bar" :class="{ 'chart-bar--parts': parts }" :style="{ height: `${(b.value / top) * 100}%` }">
            <i v-for="p in partsIn(b)" :key="p.name" class="chart-part" :style="{ flexGrow: p.value, background: p.color }" />
          </div>
        </div>
        <div v-if="shown" class="chart-tip" :class="{ 'chart-tip--parts': parts }" role="status" :style="tipAt">
          {{ shown.label }} <strong>{{ format(shown.value) }}</strong>
          <span v-for="p in partsIn(shown)" :key="p.name" class="chart-tip__part"><span class="state" :style="{ '--tone': p.color }">{{ p.name }}</span> {{ format(p.value) }}</span>
        </div>
      </div>
      <div class="chart-days" aria-hidden="true">
        <span v-for="(b, i) in bars" :key="b.label"><template v-if="(bars.length - 1 - i) % labelled === 0">{{ b.first }}</template></span>
      </div>
      <div class="chart-table">
        <table>
          <caption>{{ title }}</caption>
          <thead><tr><th scope="col">Day</th><th scope="col">{{ unit }}</th><th v-for="p in parts" :key="p.name" scope="col">{{ p.name }}</th></tr></thead>
          <tbody>
            <tr v-for="b in bars" :key="b.label"><th scope="row">{{ b.label }}</th><td>{{ format(b.value) }}</td><td v-for="(p, i) in parts" :key="p.name">{{ format(b.parts[i]) }}</td></tr>
          </tbody>
        </table>
      </div>
    </div>
  </section>
</template>

<style scoped>
.chart-note,
.chart-none {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.chart-none {
  margin: 0;
  padding: 0 14px;
  font-size: var(--fs-base);
}
.chart {
  position: relative;
  display: grid;
  grid-template: 140px auto / auto minmax(0, 1fr);
  gap: 6px 10px;
  padding: 10px 14px 0;
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  color: var(--ink-3);
}
.chart-axis {
  position: relative;
  min-width: 3.6em;
}
.chart-axis > span {
  position: absolute;
  right: 0;
  line-height: 1;
  transform: translateY(50%);
}
.chart-plot {
  position: relative;
  display: flex;
  min-width: 0;
}
.chart-line {
  position: absolute;
  left: 0;
  right: 0;
  height: 1px;
  background: var(--rule);
}
.chart-day {
  position: relative;
  flex: 1 1 0;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  min-width: 0;
  padding: 0 1px;
}
.chart-day.on {
  background: var(--bg-hover);
}
.chart-bar {
  width: 100%;
  max-width: 24px;
  min-height: 2px;
  border-radius: var(--r-xs) var(--r-xs) 0 0;
  background: var(--ink-4);
}
.chart-day.last > .chart-bar:not(.chart-bar--parts) {
  background: var(--accent); /* today */
}
.chart-bar--parts {
  display: flex;
  flex-direction: column-reverse;
  gap: 2px;
  overflow: hidden;
  background: none;
}
.chart-part {
  flex: 1 1 0;
  min-height: 1px;
}
.chart-tip {
  z-index: 1;
  position: absolute;
  bottom: calc(100% - 8px);
  padding: 4px 8px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  color: var(--ink-2);
  white-space: nowrap;
  pointer-events: none;
}
.chart-tip--parts {
  top: 0;
  bottom: auto;
}
.chart-tip__part {
  display: flex;
  justify-content: space-between;
  gap: 12px;
}
.chart-tip strong {
  margin-left: 6px;
  font-weight: var(--fw-medium);
  color: var(--ink);
}
.chart-days {
  grid-column: 2;
  display: flex;
  height: 18px;
}
.chart-days > span {
  flex: 1 1 0;
  display: flex;
  justify-content: center;
  min-width: 0;
  white-space: nowrap;
}
/* The last day ends where its bar does. */
.chart-days > :last-child {
  justify-content: flex-end;
}
/* For who cannot see the bars. A table is never narrower than its text, the box around it is. */
.chart-table {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
</style>
