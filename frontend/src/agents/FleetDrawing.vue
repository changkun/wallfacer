<script setup lang="ts">
// The picture of a fleet, from the task to its result. It is as wide as its
// place and never wider. Where agents plan the work themselves, their order
// means nothing, so each can be dragged to where it reads best.
import { computed, onBeforeUnmount, onMounted, ref } from 'vue';
import { getStored, removeStored, setStored } from '../lib/storage';
import { draw, HEIGHT, RESULT, TASK, type Box, type Place } from './fleetLayout';
import type { Coordination, Step } from './flowDraft';

const props = defineProps<{
  stages: Step[][];
  how: Coordination;
  /** The fleet whose places are kept in this browser. */
  fleet?: string;
  /** How the agents did in a run: running, done or failed. */
  states?: Record<string, string>;
}>();
const emit = defineEmits<{ open: [agent: string] }>();

const STATES: Record<string, { label: string; color: string }> = {
  running: { label: 'Running', color: 'var(--run-ink)' },
  done: { label: 'Done', color: 'var(--ok-ink)' },
  failed: { label: 'Failed', color: 'var(--err-ink)' },
};

const area = ref<HTMLElement | null>(null);
const width = ref(760);
let resized: ResizeObserver | undefined;
const measure = () => { width.value = area.value?.clientWidth || width.value; };
onMounted(() => {
  measure();
  resized = new ResizeObserver(measure);
  resized.observe(area.value!);
});
onBeforeUnmount(() => resized?.disconnect());

const key = computed(() => (props.fleet ? `agc-pos:${props.fleet}` : ''));
function stored(): Record<string, Place> {
  try {
    const read: unknown = JSON.parse((key.value && getStored(key.value)) || '{}');
    return Object.fromEntries(Object.entries(read ?? {}).filter(([, p]) => Number.isFinite(p?.x) && Number.isFinite(p?.y)));
  } catch { return {}; }
}
const kept = ref(stored());
const drawing = computed(() => draw(props.stages, props.how, width.value, kept.value));
const steps = computed(() => new Map(props.stages.flat().map((s) => [s.agent, s])));
const free = computed(() => props.how !== 'sequence');

function reset() {
  kept.value = {};
  if (key.value) removeStored(key.value);
}

let drag: { box: Box; x: number; y: number; going: boolean } | null = null;
let dragged = false;
function onDown(e: PointerEvent, box: Box) {
  dragged = false;
  if (free.value && !e.button) drag = { box, x: e.clientX, y: e.clientY, going: false };
}
function onMove(e: PointerEvent) {
  if (!drag) return;
  const [dx, dy] = [e.clientX - drag.x, e.clientY - drag.y];
  if (!drag.going) {
    if (Math.hypot(dx, dy) < 5) return;
    drag.going = true;
    (e.currentTarget as Element).setPointerCapture?.(e.pointerId);
  }
  const x = Math.min(width.value - drag.box.width, Math.max(0, drag.box.x + dx));
  kept.value = { ...kept.value, [drag.box.id]: { x: Math.round(x), y: Math.round(Math.max(0, drag.box.y + dy)) } };
}
function onUp() {
  dragged = !!drag?.going;
  if (dragged && key.value) setStored(key.value, JSON.stringify(kept.value));
  drag = null;
}
function onPress(agent: string) {
  // The press that ends a drag opens nothing.
  if (!dragged) emit('open', agent);
  dragged = false;
}

const place = (b: Box) => ({ left: `${b.x}px`, top: `${b.y}px`, width: `${b.width}px`, height: `${HEIGHT}px` });
function underName(agent: string): string {
  const step = steps.value.get(agent);
  if (!step?.name) return 'No such agent';
  return !free.value && step.optional ? 'May fail' : '';
}
</script>

<template>
  <div class="fleet-drawing">
    <div ref="area" class="fleet-drawing__area" :style="{ height: `${drawing.height}px` }" role="group" aria-label="Drawing of the fleet">
      <svg class="fleet-drawing__lines" aria-hidden="true">
        <defs>
          <marker id="fleet-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 1 7 4 0 7z" /></marker>
        </defs>
        <path
          v-for="line in drawing.lines" :key="`${line.from} ${line.to}`" :d="line.path" :class="`fleet-line fleet-line--${line.kind}`"
          marker-end="url(#fleet-arrow)" :marker-start="line.kind === 'any' ? 'url(#fleet-arrow)' : undefined"
        />
      </svg>
      <template v-for="box in drawing.boxes" :key="box.id">
        <div v-if="box.id === TASK || box.id === RESULT" class="fleet-node fleet-node--end" :style="place(box)">{{ box.id === TASK ? 'Task' : 'Result' }}</div>
        <button
          v-else type="button" class="fleet-node" :class="{ 'fleet-node--missing': !steps.get(box.id)?.name, 'fleet-node--free': free }" :style="place(box)"
          :disabled="!steps.get(box.id)?.name" :title="steps.get(box.id)?.name || box.id"
          @pointerdown="onDown($event, box)" @pointermove="onMove" @pointerup="onUp" @pointercancel="onUp" @click="onPress(box.id)"
        >
          <span class="fleet-node__name">{{ steps.get(box.id)?.name || box.id }}</span>
          <span v-if="states?.[box.id]" class="fleet-node__note" :style="{ color: STATES[states[box.id]]?.color }">{{ STATES[states[box.id]]?.label ?? 'Other' }}</span>
          <span v-else-if="underName(box.id)" class="fleet-node__note">{{ underName(box.id) }}</span>
        </button>
      </template>
    </div>
    <button v-if="free && Object.keys(kept).length" type="button" class="btn ghost sm fleet-drawing__reset" @click="reset">Reset layout</button>
  </div>
</template>

<style scoped>
.fleet-drawing {
  position: relative;
}
.fleet-drawing__area {
  position: relative;
}
.fleet-drawing__lines {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
}
.fleet-drawing__lines marker path {
  fill: var(--ink-3);
}
.fleet-line {
  fill: none;
  stroke: var(--ink-4);
  stroke-width: 1.4;
}
.fleet-line--any {
  stroke-dasharray: 3 3;
}
.fleet-node {
  position: absolute;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  box-sizing: border-box;
  padding: 0 4px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-sm);
  cursor: pointer;
  user-select: none;
}
.fleet-node:hover:not(:disabled) {
  border-color: var(--ink-3);
}
.fleet-node--free {
  touch-action: none;
}
.fleet-node--end {
  border-style: dashed;
  background: none;
  color: var(--ink-3);
  cursor: default;
}
.fleet-node--missing {
  border-color: var(--err);
  color: var(--err-ink);
  cursor: default;
}
.fleet-node__name {
  display: -webkit-box;
  max-width: 100%;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  font-weight: var(--fw-medium);
  line-height: 1.2;
  text-align: center;
  hyphens: auto;
  overflow-wrap: anywhere;
}
.fleet-node:has(.fleet-node__note) > .fleet-node__name {
  -webkit-line-clamp: 1;
}
.fleet-node__note {
  max-width: 100%;
  overflow: hidden;
  font-size: var(--fs-10);
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.fleet-node--missing > .fleet-node__note {
  color: inherit;
}
.fleet-drawing__reset {
  margin-top: 12px;
}
</style>
