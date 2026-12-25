<script setup lang="ts">
// Where the time went: every step of the present attempt, drawn on an axis of
// working time.
import { computed } from 'vue';
import type { SpanResult } from '../../api/types';
import { cost, dateTime, duration, time } from '../../lib/format';
import { useNow } from '../../lib/useNow';
import LoadState from '../../ui/LoadState.vue';
import type { Resource } from '../../ui/resource';
import OpenSection from './OpenSection.vue';
import type { Step, Timeline } from './spans';

const props = defineProps<{ of: Resource<SpanResult[]>; timeline: Timeline }>();
const now = useNow();

const note = computed(() => (props.timeline.working ? `${duration(props.timeline.working)} of work; the time in which nothing was done is left out` : ''));
const share = (ms: number) => (props.timeline.working ? (ms / props.timeline.working) * 100 : 0);
const took = (s: Step) => (s.broken ? 'Broken off' : duration(s.ms));
</script>

<template>
  <OpenSection title="Steps in time" :note="note">
    <LoadState :of="of" failed="The timeline could not be loaded." :is-empty="() => !timeline.steps.length">
      <template #empty><p class="timeline__quiet">No agent has worked on the task in this attempt.</p></template>
      <template #default>
        <ol class="timeline">
          <li v-for="s in timeline.steps" :key="s.id" :class="[`is-${s.kind}`, { 'is-running': s.running }]">
            <time :title="dateTime(s.at, now)">{{ time(s.at) }}</time>
            <span class="timeline__name">{{ s.name }}</span>
            <span class="timeline__axis" aria-hidden="true"><i :style="{ left: `${share(s.offset)}%`, width: `${share(s.ms)}%` }" /></span>
            <span class="timeline__took">{{ took(s) }}</span>
            <span class="timeline__cost">{{ s.cost ? cost(s.cost) : '' }}</span>
          </li>
        </ol>
      </template>
    </LoadState>
  </OpenSection>
</template>

<style scoped>
.timeline {
  display: grid;
  grid-template-columns: auto minmax(90px, auto) 1fr auto auto;
  margin: 0;
  padding: 0;
  list-style: none;
}
.timeline > li {
  display: grid;
  grid-column: 1 / -1;
  grid-template-columns: subgrid;
  align-items: center;
  column-gap: 14px;
  min-height: 28px;
}
.timeline > li + li {
  border-top: 1px solid var(--rule);
}
.timeline time,
.timeline__took,
.timeline__cost,
.timeline__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.timeline__took,
.timeline__cost {
  text-align: right;
}
.timeline__took {
  color: var(--ink-2);
}
.timeline__axis {
  position: relative;
  height: 8px;
  overflow: hidden;
  border-radius: var(--r-pill);
  background: var(--bg-sunk);
}
.timeline__axis > i {
  position: absolute;
  inset-block: 0;
  min-width: 2px;
  border-radius: var(--r-pill);
  background: var(--ink-4);
}
.is-agent > .timeline__axis > i { background: var(--run); }
.is-test > .timeline__axis > i { background: var(--warn); }
.is-running > .timeline__axis > i {
  animation: om-pulse-bar 1.6s ease-in-out infinite;
}
@keyframes om-pulse-bar {
  50% { opacity: 0.5; }
}
@media (max-width: 720px) {
  .timeline {
    grid-template-columns: auto 1fr auto auto;
  }
  .timeline__axis {
    order: 1;
    grid-column: 1 / -1;
    margin-bottom: 6px;
  }
}
@media (prefers-reduced-motion: reduce) {
  .is-running > .timeline__axis > i {
    animation: none;
  }
}
</style>
