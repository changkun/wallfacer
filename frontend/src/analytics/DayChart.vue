<script setup lang="ts">
// A bar for each day of a period. The value of a day shows on hover, and with
// the arrow keys; a screen reader gets the same numbers as a table.
import { computed, ref } from 'vue';
import { barsOf, marksUpTo } from './days';

const props = defineProps<{
  title: string;
  days: { date: string; value: number }[];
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
/** Every how many bars a day is written below, so that at most six are. */
const labelled = computed(() => Math.ceil(bars.value.length / 6));

const at = ref<number | null>(null);
const shown = computed(() => (at.value === null ? undefined : bars.value[at.value]));
const middle = computed(() => (((at.value ?? 0) + 0.5) / bars.value.length) * 100);

function onKey(e: KeyboardEvent) {
  const last = bars.value.length - 1;
  const from = at.value ?? last;
  const to = { ArrowLeft: Math.max(0, from - 1), ArrowRight: Math.min(last, from + 1), Home: 0, End: last }[e.key];
  if (to === undefined) return;
  e.preventDefault();
  at.value = to;
}
</script>

<template>
  <section class="card" :aria-label="title">
    <div class="card-head chart-head">
      <h2 class="chart-title">{{ title }}</h2>
      <span v-if="chart.each > 1" class="chart-note">{{ chart.each }} days in each bar</span>
    </div>
    <p v-if="empty" class="chart-none">{{ none }}</p>
    <div v-else class="chart">
      <div class="chart-axis" aria-hidden="true">
        <span v-for="m in marks" :key="m" :style="{ bottom: `${(m / top) * 100}%` }">{{ format(m) }}</span>
      </div>
      <div
        class="chart-plot" role="group" tabindex="0" :aria-label="`${title}. The arrow keys move from bar to bar.`"
        @keydown="onKey" @focus="at ??= bars.length - 1" @blur="at = null" @pointerleave="at = null"
      >
        <i v-for="m in marks" :key="m" class="chart-line" :style="{ bottom: `${(m / top) * 100}%` }" />
        <div v-for="(b, i) in bars" :key="b.label" class="chart-day" :class="{ on: i === at }" @pointerenter="at = i">
          <i v-if="b.value" class="chart-bar" :style="{ height: `${(b.value / top) * 100}%` }" />
        </div>
        <div v-if="shown" class="chart-tip" role="status" :style="{ left: `${middle}%`, transform: `translateX(-${middle}%)` }">
          {{ shown.label }} <strong>{{ format(shown.value) }}</strong>
        </div>
      </div>
      <div class="chart-days" aria-hidden="true">
        <span v-for="(b, i) in bars" :key="b.label"><template v-if="(bars.length - 1 - i) % labelled === 0">{{ b.label.split(/,| to /)[0] }}</template></span>
      </div>
      <table class="chart-table">
        <caption>{{ title }}</caption>
        <thead><tr><th scope="col">Day</th><th scope="col">{{ unit }}</th></tr></thead>
        <tbody>
          <tr v-for="b in bars" :key="b.label"><th scope="row">{{ b.label }}</th><td>{{ format(b.value) }}</td></tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.chart-head {
  justify-content: space-between;
}
.chart-title {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.chart-note,
.chart-none {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.chart-none {
  margin: 0;
  padding: 14px;
}
.chart {
  position: relative;
  display: grid;
  grid-template: 140px auto / auto 1fr;
  gap: 6px 10px;
  padding: 18px 24px 12px 14px;
  font-size: var(--fs-10);
  font-variant-numeric: tabular-nums;
  color: var(--ink-3);
}
.chart-axis {
  position: relative;
  min-width: 44px;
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
  background: var(--accent);
}
.chart-tip {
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
.chart-tip strong {
  margin-left: 6px;
  font-weight: var(--fw-medium);
  color: var(--ink);
}
.chart-days {
  grid-column: 2;
  display: flex;
  height: 14px;
}
.chart-days > span {
  flex: 1 1 0;
  display: flex;
  justify-content: center;
  min-width: 0;
  white-space: nowrap;
}
.chart-table {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
</style>
