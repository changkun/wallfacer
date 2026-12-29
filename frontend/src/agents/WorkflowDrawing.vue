<script setup lang="ts">
// The drawing of a workflow, from the task to the person who gets the work. It is as wide as
// its place and never wider. Where agents can be put in, it is what the person builds with.
import { computed, ref } from 'vue';
import type { Agent } from '../api/types';
import { plural } from '../lib/format';
import { useSize } from '../lib/useSize';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import MarkTile from '../ui/MarkTile.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { draw, FIRST, HEIGHT, PERSON, TASK, type Box } from './drawing';
import { markOf } from './marks';
import type { AgentState } from './run';
import type { Coordination, Step } from './workflow';

const props = defineProps<{
  stages: Step[][];
  how: Coordination;
  /** The agents that can be put in. Without it, the drawing cannot be changed. */
  offered?: Agent[];
  /** The agent whose settings are shown. Without it, no agent can be pressed. */
  selected?: string;
  /** All agents by their short names, for the marks of those in the drawing. */
  agents?: ReadonlyMap<string, Agent>;
  /** How the agents did in a task. */
  states?: Record<string, AgentState>;
}>();
const emit = defineEmits<{ select: [agent: string]; add: [agent: string, at: number] }>();

const area = ref<HTMLElement | null>(null);
const size = useSize(area);
const drawing = computed(() => draw(props.stages, props.how, size.width || 760));
const steps = computed(() => new Map(props.stages.flat().map((s) => [s.agent, s])));
const choices = computed(() => (props.offered ?? []).map((a) => ({ id: a.slug, label: a.title || a.slug, hint: a.description || undefined })));

const place = (b: Box) => ({ left: `${b.x}px`, top: `${b.y}px`, width: `${b.width}px`, height: `${HEIGHT}px` });
const middle = (p: { x: number; y: number }) => ({ left: `${p.x}px`, top: `${p.y}px` });
/** The mark of an agent, where its box has room for one. */
const WIDE = 128;
function mark({ id, width }: Box) {
  const agent = props.agents?.get(id);
  return agent && width >= WIDE ? markOf(agent, agent.title || id) : undefined;
}
/** What is said of an agent while no task is shown. */
function about(agent: string): string {
  const step = steps.value.get(agent);
  if (!step?.name) return 'Agent not found';
  if (props.how !== 'sequence') return '';
  return step.backTo ? 'Checks the work' : step.optional ? 'Optional' : '';
}
</script>

<template>
  <div ref="area" class="drawing" :style="{ height: `${drawing.height}px` }" role="group" aria-label="Workflow">
    <svg class="drawing__lines" aria-hidden="true">
      <defs>
        <marker id="workflow-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 1 7 4 0 7z" /></marker>
      </defs>
      <path
        v-for="line in drawing.lines" :key="`${line.from} ${line.to}`" :d="line.path" :class="`drawing__line is-${line.kind}`"
        marker-end="url(#workflow-arrow)" :marker-start="line.kind === 'any' ? 'url(#workflow-arrow)' : undefined"
      />
      <path v-for="back in drawing.backs" :key="`${back.from} back`" :d="back.path" class="drawing__line is-back" marker-end="url(#workflow-arrow)" />
    </svg>
    <span v-for="back in drawing.backs" :key="back.from" class="drawing__rounds" :style="{ ...middle(back), maxWidth: `${back.room}px` }">max {{ plural(back.atMost, 'round') }}</span>

    <template v-for="box in drawing.boxes" :key="box.id">
      <div v-if="box.id === TASK || box.id === PERSON" class="node node--end" :style="place(box)">{{ box.id === TASK ? 'Task' : 'You' }}</div>
      <span v-else-if="box.id === FIRST" class="drawing__first" :style="place(box)">
        <AppMenu v-if="offered" :items="choices" label="Add agent" align="start" button-class="drawing__add-first" @select="emit('add', $event, 0)"><AppIcon name="add" :size="14" /> Add agent</AppMenu>
      </span>
      <component
        :is="selected === undefined ? 'div' : 'button'" v-else :type="selected === undefined ? undefined : 'button'"
        class="node" :class="{ 'node--missing': !steps.get(box.id)?.name, 'is-selected': selected === box.id }" :style="place(box)"
        :aria-pressed="selected === undefined ? undefined : selected === box.id" :title="steps.get(box.id)?.name || box.id"
        @click="selected !== undefined && emit('select', box.id)"
      >
        <MarkTile v-if="mark(box)" v-bind="mark(box)!" :size="30" />
        <span class="node__words" :class="{ 'node__words--beside': mark(box) }">
          <span class="node__name">{{ steps.get(box.id)?.name || box.id }}</span>
          <template v-if="states?.[box.id]">
            <span class="node__state"><StateGlyph :glyph="states[box.id].glyph" label="" :size="11" /> {{ states[box.id].label }}</span>
            <span class="node__note" :title="states[box.id].numbers">{{ states[box.id].numbers }}</span>
          </template>
          <span v-else-if="about(box.id)" class="node__note">{{ about(box.id) }}</span>
        </span>
      </component>
    </template>

    <template v-if="offered">
      <span v-for="gap in drawing.gaps" :key="gap.at" class="drawing__gap" :style="middle(gap)">
        <AppMenu
          :items="choices" icon="add" :label="choices.length ? 'Add agent' : 'All agents are already in the workflow'" align="start" button-class="reach drawing__add"
          :disabled="!choices.length" @select="emit('add', $event, gap.at)"
        />
      </span>
    </template>
  </div>
</template>

<style scoped>
.drawing {
  position: relative;
}
.drawing__lines {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  overflow: visible;
}
.drawing__lines marker path {
  fill: var(--ink-3);
}
.drawing__line {
  fill: none;
  stroke: var(--ink-4);
  stroke-width: 1.4;
}
.drawing__line.is-any {
  stroke-dasharray: 3 3;
}
.drawing__line.is-back {
  stroke: var(--warn);
}
.drawing__rounds,
.drawing__gap {
  position: absolute;
  translate: -50% -50%;
}
.drawing__rounds {
  box-sizing: border-box;
  width: max-content;
  padding: 0 6px;
  background: var(--behind, var(--bg));
  font-size: var(--fs-sm);
  line-height: 1.3;
  color: var(--ink-2);
  text-align: center;
}
.drawing__gap :deep(.drawing__add) {
  display: grid;
  place-items: center;
  width: 20px;
  height: 20px;
  padding: 0;
  border: 1px solid var(--rule-2);
  border-radius: 50%;
  background: var(--bg-card);
  color: var(--ink-3);
  cursor: pointer;
}
.drawing__gap :deep(.drawing__add > svg) {
  width: 12px;
  height: 12px;
}
.drawing__gap :deep(.drawing__add:hover:not(:disabled)),
.drawing__gap :deep(.drawing__add.on) {
  border-color: var(--ink-3);
  color: var(--ink);
}
.drawing__gap :deep(.drawing__add:disabled) {
  opacity: 0.5;
  cursor: default;
}
.drawing__first {
  position: absolute;
}
.drawing__first :deep(.drawing__add-first) {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  width: 100%;
  height: 100%;
  padding: 0;
  border: 1px dashed var(--rule-2);
  border-radius: var(--r-lg);
  background: none;
  color: var(--ink-2);
  font: inherit;
  font-size: var(--fs-base);
  cursor: pointer;
}
.drawing__first :deep(.drawing__add-first:is(:hover, .on)) {
  border-color: var(--ink-4);
  color: var(--ink);
}
.node {
  position: absolute;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 9px;
  box-sizing: border-box;
  padding: 0 4px;
  border: 1px solid var(--rule-2);
  border-radius: var(--r-lg);
  background: var(--bg-card);
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  user-select: none;
}
button.node {
  cursor: pointer;
}
button.node:hover {
  border-color: var(--ink-4);
}
.node.is-selected,
button.node.is-selected:hover {
  border-color: var(--ink);
  box-shadow: 0 0 0 1px var(--ink);
}
.node--end {
  border-color: transparent;
  background: var(--bg-active);
  color: var(--ink-2);
  font-size: var(--fs-sm);
}
.node--missing {
  border-color: var(--err);
  color: var(--err-ink);
}
.node__words {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1px;
  min-width: 0;
}
.node__words--beside {
  align-items: flex-start;
}
.node__name {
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
.node:has(.node__state, .node__note) .node__name {
  -webkit-line-clamp: 1;
}
.node__words--beside > .node__name {
  text-align: left;
}
.node__state {
  display: flex;
  align-items: center;
  gap: 5px;
  color: var(--ink-2);
}
.node__state,
.node__note {
  max-width: 100%;
  font-size: var(--fs-10);
  line-height: 1.35;
}
.node__note {
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.node--missing .node__note {
  color: inherit;
}
</style>
