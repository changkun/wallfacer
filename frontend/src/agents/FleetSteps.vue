<script setup lang="ts">
// The agents of a fleet that is edited, in the order of their work or, where
// the agents plan it themselves, with the one that gets the task first.
import { computed, ref } from 'vue';
import type { Agent } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu from '../ui/AppMenu.vue';
import AppSelect from '../ui/AppSelect.vue';
import { DEFAULT_INPUT, noteOf } from './fleetText';
import { added, changedStep, joined, leading, moved, removed, sourcesFor, type Coordination, type Step } from './flowDraft';

const stages = defineModel<Step[][]>({ required: true });
const props = defineProps<{ how: Coordination; agents: Agent[] }>();
const emit = defineEmits<{ open: [agent: string] }>();

const ordered = computed(() => props.how === 'sequence');
const nameOf = (s: Step) => s.name || s.agent;
const rows = computed(() => stages.value.flatMap((stage, i) => stage.map((step, j) => ({
  step, first: i === 0 && j === 0, number: j === 0 ? i + 1 : null, beside: stage.length > 1, stage: i,
}))));
const last = computed(() => stages.value.length - 1);

const addable = computed(() => props.agents.filter((a) => !rows.value.some((r) => r.step.agent === a.slug)));
function add(slug: string) {
  const agent = props.agents.find((a) => a.slug === slug);
  if (agent) stages.value = added(stages.value, agent);
}

function sources(step: Step) {
  return [{ value: '', label: DEFAULT_INPUT[step.agent] ?? 'the task' }, ...sourcesFor(stages.value, step.agent).map((s) => ({ value: s.agent, label: `the answer of ${nameOf(s)}` }))];
}
const sourceOf = (step: Step) => (sources(step).some((s) => s.value === step.from) ? step.from : '');

type Change = 'join' | 'optional';
const changes = (row: { step: Step; stage: number }) => [
  { id: 'join' as Change, label: 'Work at the same time as the step above', disabled: row.stage === 0 },
  { id: 'optional' as Change, label: 'Go on when this agent fails', checked: row.step.optional },
];
function change(step: Step, what: Change) {
  stages.value = what === 'join' ? joined(stages.value, step.agent) : changedStep(stages.value, step.agent, { optional: !step.optional });
}

const over = ref(false);
function onDrop(e: DragEvent) {
  over.value = false;
  add(e.dataTransfer?.getData('text/agent-slug') ?? '');
}
</script>

<template>
  <div class="steps" :class="{ 'steps--over': over }" @dragover.prevent="over = true" @dragleave="over = false" @drop.prevent="onDrop">
    <ol v-if="rows.length">
      <li v-for="row in rows" :key="row.step.agent" class="step" :class="{ 'step--beside': ordered && row.number === null }">
        <span v-if="ordered" class="step__number">{{ row.number ?? '' }}</span>
        <div class="step__main">
          <button v-if="row.step.name" type="button" class="step__name" @click="emit('open', row.step.agent)">{{ row.step.name }}</button>
          <span v-else class="step__name step__name--missing">“{{ row.step.agent }}” does not exist any more</span>
          <p v-if="!ordered && row.first">Gets the task</p>
          <p v-else-if="ordered && row.number === null">At the same time as the one above</p>
          <p v-if="noteOf(row.step, how)">{{ noteOf(row.step, how) }}</p>
          <p v-if="ordered && row.step.optional">The run goes on when it fails</p>
          <label v-if="ordered && row.stage > 0 && !noteOf(row.step, how)" class="step__from">
            Gets <AppSelect :model-value="sourceOf(row.step)" :options="sources(row.step)" :aria-label="`What ${nameOf(row.step)} gets`" small @update:model-value="stages = changedStep(stages, row.step.agent, { from: $event })" />
          </label>
        </div>
        <template v-if="ordered">
          <button type="button" class="icon-btn sm" :aria-label="`Move ${nameOf(row.step)} up`" title="Move up" :disabled="row.stage === 0 && !row.beside" @click="stages = moved(stages, row.step.agent, -1)"><AppIcon name="up" :size="14" /></button>
          <button type="button" class="icon-btn sm" :aria-label="`Move ${nameOf(row.step)} down`" title="Move down" :disabled="row.stage === last && !row.beside" @click="stages = moved(stages, row.step.agent, 1)"><AppIcon name="down" :size="14" /></button>
          <AppMenu :items="changes(row)" :label="`More for ${nameOf(row.step)}`" button-class="icon-btn sm" @select="change(row.step, $event)" />
        </template>
        <button v-else-if="!row.first" type="button" class="btn ghost sm" :aria-label="`Give the task to ${nameOf(row.step)}`" @click="stages = leading(stages, row.step.agent)">Give it the task</button>
        <button type="button" class="icon-btn sm danger" :aria-label="`Remove ${nameOf(row.step)}`" title="Remove" @click="stages = removed(stages, row.step.agent)"><AppIcon name="close" :size="14" /></button>
      </li>
    </ol>
    <p v-else class="steps__none">No agents yet. Add one here, or drag it from the list of agents.</p>
    <AppMenu
      :items="addable.map((a) => ({ id: a.slug, label: a.title || a.slug, hint: a.description }))" label="Add an agent" align="start" button-class="btn ghost sm"
      :disabled="!addable.length" @select="add"
    ><AppIcon name="add" :size="12" /> Add an agent</AppMenu>
    <span v-if="!addable.length" class="steps__all">Every agent is in this fleet.</span>
  </div>
</template>

<style scoped>
.steps {
  padding: 4px 12px 12px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
}
.steps--over {
  border-color: var(--accent);
  background: var(--accent-soft);
}
.steps > ol {
  margin: 0 0 10px;
  padding: 0;
  list-style: none;
}
.step {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 7px 0;
  border-top: 1px solid var(--rule);
}
.step:first-child,
.step--beside {
  border-top-color: transparent;
}
.step__number {
  flex: none;
  width: 20px;
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  color: var(--ink-3);
}
.step__main {
  flex: 1;
  min-width: 0;
}
.step__main > p {
  margin: 1px 0 0;
  font-size: var(--fs-sm);
  line-height: 1.4;
  color: var(--ink-3);
}
.step__name {
  max-width: 100%;
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  text-align: left;
  overflow-wrap: anywhere;
}
button.step__name {
  cursor: pointer;
}
button.step__name:hover {
  text-decoration: underline;
  text-underline-offset: 2px;
}
.step__name--missing {
  color: var(--err-ink);
}
.step__from {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 4px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.steps__none,
.steps__all {
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.steps__none {
  margin: 10px 0;
}
.steps__all {
  margin-left: 8px;
}
</style>
