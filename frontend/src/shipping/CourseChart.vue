<script setup lang="ts">
// When the commits of a branch came, a bar for each hour, day, week or month, with the kinds
// in their colors. A bar says its numbers under the pointer and with the arrow keys; who
// cannot see it gets them as a table.
import { computed, ref } from 'vue';
import type { CommitCourse } from '../api/types.gen';
import { date, dateTime, monthName, plural } from '../lib/format';
import { useNow } from '../lib/useNow';
import KindLegend from './KindLegend.vue';
import { partsOf, type HueOfKind } from './kinds';

const props = defineProps<{ course: CommitCourse; hueOf: HueOfKind; /** What the drawing is of. */ label: string }>();
const now = useNow();
const DAY = 24 * 60 * 60 * 1000;

const each = computed(() => {
  const [first, second] = props.course.bars;
  return first && second ? Date.parse(second.at) - Date.parse(first.at) : DAY;
});
function nameOf(at: string): string {
  if (each.value < DAY / 1.5) return dateTime(at, now.value);
  if (each.value > 300 * DAY) return String(new Date(at).getFullYear());
  if (each.value > 20 * DAY) return monthName(at.slice(0, 7));
  return each.value > 2 * DAY ? `Week of ${date(at, now.value)}` : date(at, now.value);
}

const bars = computed(() => props.course.bars.map((bar) => {
  const parts = partsOf(props.course.kinds.map((k, i) => ({ name: k.name, commits: bar.commits[i] ?? 0 })), props.hueOf).filter((p) => p.commits);
  return { at: bar.at, name: nameOf(bar.at), parts, total: parts.reduce((n, p) => n + p.commits, 0) };
}));
const most = computed(() => Math.max(1, ...bars.value.map((b) => b.total)));
const legend = computed(() => partsOf(props.course.kinds, props.hueOf));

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
  <figure class="course">
    <div
      class="course__plot" role="group" tabindex="0" :aria-label="`${label}. Use the arrow keys to move between bars.`"
      @keydown="onKey" @focus="at ??= bars.length - 1" @blur="at = null" @pointerleave="at = null"
    >
      <span v-for="(bar, i) in bars" :key="bar.at" class="course__slot" :class="{ 'course__slot--at': i === at }" @pointerenter="at = i">
        <span class="course__bar" :style="{ height: `${(bar.total / most) * 100}%` }">
          <i v-for="part in bar.parts" :key="part.name" :style="{ flexGrow: part.commits, background: part.hue }" />
        </span>
      </span>
      <div v-if="shown" class="course__tip" role="status" :style="{ left: `${middle}%`, transform: `translateX(-${middle}%)` }">
        <strong>{{ plural(shown.total, 'commit') }}</strong> {{ shown.name }}
        <span v-for="part in legend.length > 1 ? shown.parts : []" :key="part.name"><i :style="{ background: part.hue }" />{{ part.name }} {{ part.commits }}</span>
      </div>
    </div>
    <div class="course__ends" aria-hidden="true"><span>{{ bars[0]?.name }}</span><span>{{ bars.at(-1)?.name }}</span></div>
    <figcaption v-if="legend.length > 1"><KindLegend class="course__legend" :parts="legend" /></figcaption>
    <table class="course__table">
      <caption>{{ label }}</caption>
      <thead><tr><th scope="col">Time</th><th scope="col">Commits</th></tr></thead>
      <tbody><tr v-for="bar in bars" :key="bar.at"><th scope="row">{{ bar.name }}</th><td>{{ bar.total }}</td></tr></tbody>
    </table>
  </figure>
</template>

<style scoped>
.course {
  position: relative;
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-10);
  font-variant-numeric: tabular-nums;
}
.course__plot {
  position: relative;
  display: flex;
  height: 72px;
  border-bottom: 1px solid var(--rule-2);
}
.course__slot {
  flex: 1 1 0;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  min-width: 0;
  padding: 0 1px;
}
.course__slot--at {
  background: var(--bg-hover);
}
.course__bar {
  display: flex;
  flex-direction: column-reverse;
  gap: 1px;
  overflow: hidden;
  width: 100%;
  max-width: 24px;
  border-radius: var(--r-xs) var(--r-xs) 0 0;
}
.course__bar > i {
  flex-basis: 0;
  min-height: 2px;
}
.course__tip {
  position: absolute;
  bottom: calc(100% + 4px);
  display: flex;
  gap: 8px;
  padding: 5px 9px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  box-shadow: var(--sh-2);
  color: var(--ink-2);
  white-space: nowrap;
  pointer-events: none;
}
.course__tip strong {
  color: var(--ink);
  font-weight: var(--fw-medium);
}
.course__ends {
  display: flex;
  justify-content: space-between;
  margin-top: 5px;
}
.course__legend {
  margin-top: 8px;
}
.course__tip i {
  display: inline-block;
  width: 8px;
  height: 8px;
  margin-right: 6px;
  border-radius: var(--r-xs);
}
.course__table {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
</style>
