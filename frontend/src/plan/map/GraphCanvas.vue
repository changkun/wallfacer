<script setup lang="ts">
// The drawing of the graph: specs as squares, tasks as circles, an arrow from
// what comes first to what comes after. It starts with everything in sight; it
// is moved by dragging or scrolling, zoomed with two fingers, the wheel or the
// buttons, and walked through with the arrow keys.
import { computed, onMounted, reactive, ref, shallowRef, watch } from 'vue';
import type { GraphEdge, GraphNode } from '../../api/types';
import { GLYPH_COLOR } from '../../lib/labels';
import { useView } from '../../ui/useView';
import { fit, type Point } from '../../ui/view';
import ViewTools from '../../ui/ViewTools.vue';
import { onPath, stateOf, type Graph } from './graph';
import { layout } from './layout';
import { BELOW, LINE, namesWithRoom, type WidthOf } from './names';
import { MARGIN, neighbour, reveal } from './view';

const props = defineProps<{
  graph: Graph;
  selected: string | null;
  /** The nodes that wait for a step of the person. */
  ready: ReadonlySet<string>;
}>();
const emit = defineEmits<{ select: [id: string]; open: [id: string] }>();

const area = ref<HTMLElement | null>(null);

// The nodes that were dragged stay where they were put until the graph has others.
const moved = reactive(new Map<string, Point>());
const placed = ref(new Map<string, Point>());
const at = computed(() => new Map([...placed.value, ...[...moved].filter(([id]) => placed.value.has(id))]));

function place() {
  placed.value = layout(props.graph.nodes, props.graph.edges, { width: size.width - 2 * MARGIN.side, height: size.height - MARGIN.top - MARGIN.bottom });
}
const { view, size, showAll, zoomBy, pressed, on } = useView(area, {
  whole: (room) => fit(at.value.values(), room, MARGIN),
  onSize() { if (!moved.size) place(); },
  // A node goes with the pointer that is on it.
  grab(e) {
    const id = (e.target as Element).closest<SVGElement>('[data-node]')?.dataset.node;
    const from = id && at.value.get(id);
    return from ? (by) => moved.set(id, { x: from.x + by.x / view.value.scale, y: from.y + by.y / view.value.scale }) : undefined;
  },
});
function reset() {
  moved.clear();
  place();
  showAll();
}
const structure = computed(() => `${props.graph.nodes.map((n) => n.id).join()}|${props.graph.edges.map((e) => `${e.from}>${e.to}`).join()}`);
watch(structure, reset, { immediate: true });

/** Measures a name in the typeface of the page, once that is loaded. */
const widthOf = shallowRef<WidthOf>();
async function measureText() {
  const pen = document.createElement('canvas').getContext('2d');
  if (!pen) return;
  await document.fonts?.ready;
  if (!area.value) return;
  pen.font = `500 11px ${getComputedStyle(area.value).fontFamily}`;
  const known = new Map<string, number>();
  widthOf.value = (text) => {
    if (!known.has(text)) known.set(text, pen.measureText(text).width);
    return known.get(text)!;
  };
}
onMounted(measureText);

// --- What is drawn, in points of the screen relative to view.x and view.y. ---

const LIVE = new Set(['in_progress', 'committing', 'waiting']);
const radius = computed(() => Math.max(5, Math.min(12, 10 * view.value.scale)));
const spot = (id: string): Point => {
  const p = at.value.get(id) ?? { x: 0, y: 0 };
  return { x: p.x * view.value.scale, y: p.y * view.value.scale };
};
const critical = computed(() => new Set(props.graph.critical));
const focused = ref<string | null>(null);
const pointed = ref<string | null>(null);

const names = computed(() => {
  const weight = (n: GraphNode) => {
    if (n.id === pointed.value || n.id === props.selected || n.id === focused.value) return 0;
    if (LIVE.has(n.status) || n.status === 'failed') return 1;
    if (critical.value.has(n.id)) return 2;
    return props.ready.has(n.id) ? 3 : 4;
  };
  const nodes = [...props.graph.nodes].sort((a, b) => weight(a) - weight(b));
  return namesWithRoom(nodes.map((n) => ({ id: n.id, name: n.label, point: spot(n.id), always: weight(n) === 0 })), widthOf.value);
});

const isOnPath = computed(() => onPath(props.graph));
const colorOf = (n: GraphNode) => GLYPH_COLOR[stateOf(n.status).glyph];
function path({ from, to }: GraphEdge): string {
  const [a, b] = [spot(from), spot(to)];
  const way = b.x >= a.x ? 1 : -1;
  const [x1, x2] = [a.x + way * (radius.value + 1), b.x - way * (radius.value + 3)];
  const bend = Math.max(24 * view.value.scale, Math.abs(x2 - x1) / 2) * way;
  return `M${x1} ${a.y}C${x1 + bend} ${a.y} ${x2 - bend} ${b.y} ${x2} ${b.y}`;
}

// --- The keyboard. Tab reaches one node, the arrow keys go to the others. ---

const entry = computed(() => [focused.value, props.selected, props.graph.nodes[0]?.id].find((id) => id && at.value.has(id)));
const show = (id: string) => { view.value = reveal(view.value, at.value.get(id)!, size); };
function onFocus(id: string, e: FocusEvent) {
  focused.value = id;
  if ((e.target as Element).matches(':focus-visible')) show(id);
}
function onKeydown(e: KeyboardEvent) {
  if (e.metaKey || e.ctrlKey || e.altKey) return;
  const id = (e.target as Element).closest<SVGElement>('[data-node]')?.dataset.node;
  const next = id && neighbour(at.value, id, e.key);
  if (next) area.value!.querySelector<SVGElement>(`[data-node="${CSS.escape(next)}"]`)?.focus();
  else if (id && (e.key === 'Enter' || e.key === ' ')) emit('select', id);
  else if (!pressed(e.key) && !(id && e.key.startsWith('Arrow'))) return;
  e.preventDefault();
}
// Selected in a list beside the drawing, it may be out of sight.
watch(() => props.selected, (id) => { if (id && at.value.has(id)) show(id); });

const describe = (n: GraphNode) => `${n.kind === 'spec' ? 'Spec' : n.status === 'routine' ? 'Routine' : 'Task'} “${n.label}”, ${stateOf(n.status).label.toLowerCase()}${n.archived && n.status !== 'archived' ? ', archived' : ''}${props.graph.blocked.has(n.id) ? ', blocked' : ''}`;
</script>

<template>
  <div ref="area" class="graph" @keydown="onKeydown" v-on="on">
    <svg class="graph__svg" role="group" aria-label="Specs and tasks. Use the arrow keys to move.">
      <defs>
        <marker v-for="kind in ['plain', 'dispatch', 'chain']" :id="`graph-arrow-${kind}`" :key="kind" viewBox="0 0 8 8" refX="6" refY="4" markerWidth="7" markerHeight="7" markerUnits="userSpaceOnUse" orient="auto">
          <path d="M0 0L8 4L0 8z" :class="`graph__head graph__head--${kind}`" />
        </marker>
      </defs>
      <g :transform="`translate(${view.x} ${view.y})`">
        <path
          v-for="e in graph.edges" :key="`${e.kind}:${e.from}>${e.to}`" :d="path(e)"
          class="graph__edge" :class="[`graph__edge--${e.kind}`, { 'graph__edge--chain': isOnPath(e), 'graph__edge--near': e.from === selected || e.to === selected }]"
          :marker-end="`url(#graph-arrow-${isOnPath(e) ? 'chain' : e.kind === 'dispatch' ? 'dispatch' : 'plain'})`"
        />
        <g
          v-for="n in graph.nodes" :key="n.id" :data-node="n.id" :transform="`translate(${spot(n.id).x} ${spot(n.id).y})`"
          class="graph__node" :class="{ 'graph__node--on': n.id === selected, 'graph__node--blocked': graph.blocked.has(n.id), 'graph__node--ready': ready.has(n.id), 'graph__node--archived': n.archived }"
          role="button" :tabindex="n.id === entry ? 0 : -1" :aria-label="describe(n)" :aria-pressed="n.id === selected"
          @click="emit('select', n.id)" @dblclick="emit('open', n.id)" @focus="onFocus(n.id, $event)" @blur="focused = null"
          @pointerenter="pointed = n.id" @pointerleave="pointed = null"
        >
          <title>{{ describe(n) }}</title>
          <circle class="graph__reach" r="18" />
          <circle v-if="LIVE.has(n.status)" class="graph__pulse" :r="radius" :style="{ stroke: colorOf(n) }" />
          <circle v-if="n.kind === 'task'" class="graph__mark" :r="radius" :style="{ '--state': colorOf(n) }" />
          <rect v-else class="graph__mark" :x="-radius * 0.9" :y="-radius * 0.9" :width="radius * 1.8" :height="radius * 1.8" :rx="radius * 0.35" :style="{ '--state': colorOf(n) }" />
          <text v-if="names.has(n.id)" class="graph__name"><tspan v-for="(line, i) in names.get(n.id)" :key="i" x="0" :y="BELOW + i * LINE">{{ line }}</tspan></text>
        </g>
      </g>
    </svg>
    <ViewTools :zoom-by="zoomBy" :show-all="showAll">
      <button v-if="moved.size" type="button" class="btn quiet" aria-label="Reset layout" title="Reset layout" @click="reset">Reset</button>
    </ViewTools>
    <div class="graph__note"><slot /></div>
  </div>
</template>

<style scoped>
.graph {
  position: relative;
  height: 100%;
  overflow: hidden;
  background: radial-gradient(circle, var(--rule) 1px, transparent 1px) 0 0 / 24px 24px;
  cursor: grab;
  touch-action: none;
  user-select: none;
  -webkit-user-select: none;
}
.graph:active {
  cursor: grabbing;
}
.graph__svg {
  display: block;
  width: 100%;
  height: 100%;
}
.graph__edge {
  fill: none;
  stroke: var(--ink-4);
  stroke-width: 1.2;
  opacity: 0.7;
}
.graph__edge--containment {
  stroke-dasharray: 2 3;
  opacity: 0.5;
}
.graph__edge--dispatch {
  stroke: var(--run);
}
.graph__edge--chain {
  stroke: var(--accent);
  stroke-width: 2;
  opacity: 1;
}
.graph__edge--near {
  stroke-width: 2;
  opacity: 1;
}
.graph__head--plain {
  fill: var(--ink-4);
}
.graph__head--dispatch {
  fill: var(--run);
}
.graph__head--chain {
  fill: var(--accent);
}
.graph__node {
  cursor: pointer;
  outline: none;
}
.graph__reach {
  fill: transparent;
}
.graph__mark {
  fill: var(--state);
  stroke: var(--bg);
  stroke-width: 2;
}
/* The archive stands apart from what is still in use: an outline without filling. */
.graph__node--archived .graph__mark {
  fill: var(--bg);
  stroke: var(--state);
}
.graph__node--archived .graph__name {
  fill: var(--ink-3);
}
.graph__node--ready .graph__mark {
  stroke: var(--ink-2);
  stroke-width: 1.5;
}
.graph__node--blocked .graph__mark {
  opacity: 0.45;
}
[data-keys] .graph__node:focus-visible .graph__reach {
  fill: var(--accent-soft);
  stroke: var(--accent);
  stroke-width: 1.5;
}
.graph__node--on .graph__mark {
  stroke: var(--accent);
  stroke-width: 3;
  opacity: 1;
}
/* The halo keeps a name readable where lines pass behind it. */
.graph__name {
  fill: var(--ink-2);
  stroke: var(--bg);
  stroke-width: 3px;
  stroke-linejoin: round;
  paint-order: stroke;
  font-size: var(--fs-10);
  font-weight: var(--fw-medium);
  text-anchor: middle;
  pointer-events: none;
}
.graph__node--on .graph__name,
.graph__node:hover .graph__name {
  fill: var(--ink);
}
.graph__pulse {
  fill: none;
  stroke-width: 2;
  transform-box: fill-box;
  transform-origin: center;
  /* How it looks where nothing moves. */
  transform: scale(1.5);
  opacity: 0.5;
  animation: spread 2s ease-out infinite;
}
.graph__note {
  position: absolute;
  left: 12px;
  top: 14px;
  right: 130px;
  pointer-events: none;
}
.graph__note > * {
  pointer-events: auto;
}
</style>
