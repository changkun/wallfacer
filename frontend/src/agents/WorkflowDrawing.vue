<script setup lang="ts">
// The drawing of a workflow, from the task to the person who gets the work. It is as wide as
// its place and never wider.
import { computed, ref } from 'vue';
import type { Agent } from '../api/types';
import { t } from '../i18n';
import { useSize } from '../lib/useSize';
import MarkTile from '../ui/MarkTile.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { draw, HEIGHT, PERSON, TASK, type Box } from './drawing';
import EndMark from './EndMark.vue';
import { markOf } from './marks';
import type { AgentState } from './run';
import type { Coordination, Step } from './workflow';

const props = defineProps<{
  stages: Step[][];
  how: Coordination;
  /** All agents by their short names, for the marks of those in the drawing. */
  agents?: ReadonlyMap<string, Agent>;
  /** How the agents did in a task. */
  states?: Record<string, AgentState>;
}>();

const area = ref<HTMLElement | null>(null);
const size = useSize(area);
const drawing = computed(() => draw(props.stages, props.how, size.width || 760));
const steps = computed(() => new Map(props.stages.flat().map((s) => [s.agent, s])));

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
  if (!step?.name) return t('Agent not found');
  if (props.how !== 'sequence') return '';
  return step.backTo ? t('Checks the work') : step.optional ? t('Optional', { as: 'step' }) : '';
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
    <span v-for="back in drawing.backs" :key="back.from" class="drawing__back" :style="{ ...middle(back), maxWidth: `${back.room}px` }">{{ tn(back.atMost, 'at most {0} time', 'at most {0} times') }}</span>

    <template v-for="box in drawing.boxes" :key="box.id">
      <div v-if="box.id === TASK || box.id === PERSON" class="node node--end" :style="place(box)"><EndMark :of="box.id === TASK ? 'task' : 'you'" /> {{ box.id === TASK ? t('Task') : t('You') }}</div>
      <div v-else class="node" :class="{ 'node--missing': !steps.get(box.id)?.name }" :style="place(box)" :title="steps.get(box.id)?.name || box.id">
        <MarkTile v-if="mark(box)" v-bind="mark(box)!" :size="30" />
        <span class="node__words" :class="{ 'node__words--beside': mark(box) }">
          <span class="node__name">{{ steps.get(box.id)?.name || box.id }}</span>
          <template v-if="states?.[box.id]">
            <span class="node__state"><StateGlyph :glyph="states[box.id].glyph" label="" :size="11" /> {{ states[box.id].label }}</span>
            <span class="node__note" :title="states[box.id].numbers">{{ states[box.id].numbers }}</span>
          </template>
          <span v-else-if="about(box.id)" class="node__note">{{ about(box.id) }}</span>
        </span>
      </div>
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
.drawing__back {
  position: absolute;
  translate: -50% -50%;
  box-sizing: border-box;
  width: max-content;
  padding: 0 6px;
  background: var(--behind, var(--bg));
  font-size: var(--fs-sm);
  line-height: 1.3;
  color: var(--ink-2);
  text-align: center;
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
.node--end {
  flex-direction: column;
  gap: 3px;
  border-color: transparent;
  background: none;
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
  font-size: var(--fs-xs);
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
