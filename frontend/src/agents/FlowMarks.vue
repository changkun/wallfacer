<script setup lang="ts">
// The small drawing of a workflow for a card: the marks of its agents, how the work goes from
// one to the next and to the person, and who can send it back.
import { computed, useId } from 'vue';
import type { Agent } from '../api/types';
import { ICONS } from '../ui/icons';
import { flowInWords, flowMarks, SIDE } from './flowMarks';
import { markOf } from './marks';
import type { Coordination, Step } from './workflow';

const props = defineProps<{ stages: Step[][]; how: Coordination; agents: ReadonlyMap<string, Agent> }>();
const drawn = computed(() => flowMarks(props.stages, props.how));
const words = computed(() => flowInWords(props.stages, props.how));
const id = useId();
const head = `url(#${id})`;
const backHead = `url(#${id}-back)`;
const nameOf = (s: Step) => s.name || s.agent;
const mark = (s: Step) => markOf(props.agents.get(s.agent), nameOf(s));
</script>

<template>
  <svg class="flow" role="img" :aria-label="words" :viewBox="`-1 -1 ${drawn.width + 2} ${drawn.height + 2}`" :style="{ maxWidth: `${drawn.width + 2}px` }">
    <defs>
      <marker v-for="back in [false, true]" :id="back ? `${id}-back` : id" :key="String(back)" viewBox="0 0 6 6" refX="4.5" refY="3" markerWidth="6" markerHeight="6" orient="auto-start-reverse" markerUnits="userSpaceOnUse">
        <path class="flow__head" :class="{ flow__back: back }" d="M1.5.8L4.5 3 1.5 5.2" />
      </marker>
    </defs>
    <path v-for="(a, i) in drawn.arrows" :key="i" class="flow__arrow" :d="a.path" :marker-end="head" :marker-start="a.both ? head : undefined" />
    <path v-for="path in drawn.backs" :key="path" class="flow__back" :d="path" :marker-end="backHead" />
    <g v-for="{ step, x, y } in drawn.marks" :key="step.agent" :transform="`translate(${x} ${y})`">
      <title>{{ nameOf(step) }}</title>
      <rect class="flow__tile" :class="{ 'flow__tile--gone': !step.name }" :width="SIDE" :height="SIDE" rx="8" :style="{ fill: mark(step).hue }" />
      <!-- eslint-disable-next-line vue/no-v-html -- the markup is the constant table of the icons -->
      <svg v-if="mark(step).icon" class="flow__icon" x="7" y="7" width="18" height="18" viewBox="0 0 24 24" v-html="ICONS[mark(step).icon!]" />
      <text v-else class="flow__letter" :x="SIDE / 2" :y="SIDE / 2">{{ nameOf(step).trim().slice(0, 1).toUpperCase() }}</text>
    </g>
    <text v-for="m in drawn.more" :key="m.x" class="flow__more" :x="m.x" :y="m.y">+{{ m.count }}</text>
    <g :transform="`translate(${drawn.end.x} ${drawn.end.y})`">
      <title>You</title>
      <circle class="flow__you" r="11.5" />
      <circle class="flow__face" cy="-2.6" r="2.7" /><path class="flow__face" d="M-5 6a5 4.6 0 0 1 10 0" />
    </g>
  </svg>
</template>

<style scoped>
.flow {
  display: block;
  width: 100%;
  overflow: visible;
}
.flow :is(.flow__arrow, .flow__back, .flow__head, .flow__face) {
  fill: none;
  stroke: var(--ink-3);
  stroke-width: 1.4;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.flow .flow__back {
  stroke: var(--warn);
  stroke-width: 1.6;
}
.flow__tile--gone {
  stroke: var(--err);
  stroke-width: 2;
}
.flow__icon {
  fill: none;
  stroke: var(--hue-fg);
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.flow__letter {
  fill: var(--hue-fg);
  font: var(--fw-medium) var(--fs-lg) / 1 var(--font-sans);
  text-anchor: middle;
  dominant-baseline: central;
}
.flow__more {
  fill: var(--ink-3);
  font-size: var(--fs-10);
}
.flow__you {
  fill: var(--bg-card);
  stroke: var(--rule-2);
}
</style>
