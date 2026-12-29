<script setup lang="ts">
// The settings of the agent that is chosen on the drawing of a workflow: when it works, what it
// gets, whether it judges the work, and what happens when it fails.
import { computed } from 'vue';
import type { Agent } from '../api/types';
import { agentLink } from '../lib/links';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import { besides, changedStep, joined, leading, MOST_ROUNDS, moved, removed, sourcesFor, stageBefore, type Coordination, type Step } from './workflow';

const props = defineProps<{
  step: Step;
  /** Its definition, if there still is one. */
  agent?: Agent;
  how: Coordination;
  /** The workflow comes with Wallfacer and cannot be changed. */
  builtin?: boolean;
}>();
const stages = defineModel<Step[][]>({ required: true });

const slug = computed(() => props.step.agent);
const nameOf = (s: Step) => s.name || s.agent;
const inOrder = computed(() => props.how === 'sequence');
const isFirst = computed(() => stages.value[0][0].agent === slug.value);
const before = computed(() => sourcesFor(stages.value, slug.value));
const beside = computed(() => besides(stages.value, slug.value));
/** Those that it works with now, or could. */
const together = computed(() => (beside.value.length ? beside.value : stageBefore(stages.value, slug.value)));
const parallel = computed(() => `Runs at the same time as ${together.value.map(nameOf).join(' and ')}`);
const judged = computed(() => before.value.find((s) => s.agent === props.step.backTo));

/** What it gets: '' for the task and all answers, a short name for one of them, and this for none. No short name has a slash. */
const TASK_ONLY = '/';
const input = computed(() => (props.step.taskOnly ? TASK_ONLY : before.value.some((s) => s.agent === props.step.from) ? props.step.from : ''));
const inputs = computed(() => [
  { value: '', label: 'Task and all answers' }, ...before.value.map((s) => ({ value: s.agent, label: `Task and the answer of ${nameOf(s)}` })), { value: TASK_ONLY, label: 'Task only' },
]);

const change = (to: Partial<Step>) => { stages.value = changedStep(stages.value, slug.value, to); };
// When one that judges the work fails, the run ends. Otherwise the work would go on as if it had passed.
const judge = (on: boolean) => change(on ? { backTo: before.value.at(-1)!.agent, optional: false } : { backTo: '' });
const move = (by: -1 | 1) => { stages.value = moved(stages.value, slug.value, by); };
const canMove = (by: -1 | 1) => !!beside.value.length || !stages.value.at(by < 0 ? 0 : -1)!.some((s) => s.agent === slug.value);
</script>

<template>
  <section class="card" :aria-label="nameOf(step)">
    <header class="card-head step__head">
      <h2>{{ nameOf(step) }}</h2>
      <RouterLink v-if="agent" class="reach link" :to="agentLink(slug)">Open agent</RouterLink>
      <span v-if="!builtin" class="step__tools">
        <template v-if="inOrder">
          <button type="button" class="icon-btn sm" aria-label="Move earlier" title="Move earlier" :disabled="!canMove(-1)" @click="move(-1)"><AppIcon name="back" :size="13" /></button>
          <button type="button" class="icon-btn sm" aria-label="Move later" title="Move later" :disabled="!canMove(1)" @click="move(1)"><AppIcon name="forward" :size="13" /></button>
        </template>
        <button v-else-if="!isFirst" type="button" class="btn quiet" @click="stages = leading(stages, slug)">Make first</button>
        <button type="button" class="btn quiet" @click="stages = removed(stages, slug)">Remove</button>
      </span>
    </header>

    <div v-if="builtin && judged" class="rows step__rows">
      <div class="row"><span class="row-main row-title">Send back to</span><span class="row-end">{{ nameOf(judged) }}</span></div>
      <div class="row"><span class="row-main row-title">Rounds</span><span class="row-end">{{ step.atMost }}</span></div>
    </div>
    <div v-else-if="!builtin && inOrder" class="rows step__rows">
      <div v-if="before.length" class="row">
        <span class="row-main row-title">Input</span>
        <span class="row-end"><AppSelect :model-value="input" :options="inputs" aria-label="Input" small @update:model-value="change($event === TASK_ONLY ? { from: '', taskOnly: true } : { from: $event, taskOnly: false })" /></span>
      </div>
      <div v-if="together.length" class="row">
        <span class="row-main row-title">{{ parallel }}</span>
        <AppSwitch class="row-end" :on="!!beside.length" :label="parallel" hide-label @change="stages = $event ? joined(stages, slug) : moved(stages, slug, 1)" />
      </div>
      <template v-if="before.length">
        <div class="row">
          <span class="row-main row-title">Send back until it passes</span>
          <AppSwitch class="row-end" :on="!!step.backTo" label="Send back until it passes" hide-label @change="judge" />
        </div>
        <template v-if="step.backTo">
          <div class="row step__of">
            <span class="row-main row-title">Send back to</span>
            <span class="row-end"><AppSelect :model-value="step.backTo" :options="before.map((s) => ({ value: s.agent, label: nameOf(s) }))" aria-label="Send back to" small @update:model-value="change({ backTo: $event })" /></span>
          </div>
          <label class="row step__of">
            <span class="row-main row-title">Rounds</span>
            <input
              type="number" class="field step__rounds" min="1" :max="MOST_ROUNDS" step="1" :value="step.atMost"
              @input="change({ atMost: ($event.target as HTMLInputElement).valueAsNumber })"
            >
          </label>
        </template>
      </template>
      <div v-if="!step.backTo || step.optional" class="row">
        <span class="row-main row-title">Continue if it fails</span>
        <AppSwitch class="row-end" :on="step.optional" label="Continue if it fails" hide-label @change="change({ optional: $event })" />
      </div>
    </div>
  </section>
</template>

<style scoped>
.step__head {
  flex-wrap: wrap;
  gap: 4px 12px;
}
.step__head:last-child {
  border-bottom: none;
}
.step__head > h2 {
  margin: 0;
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
  overflow-wrap: anywhere;
}
.step__tools {
  display: flex;
  align-items: center;
  gap: 2px;
  margin-left: auto;
}
.step__rows > .row {
  min-height: 46px;
  padding-block: 8px;
}
.step__rows .row-title {
  white-space: normal;
}
.step__rows .row-end {
  flex: 0 1 auto;
  min-width: 0;
  font-size: var(--fs-base);
}
/* What belongs to the switch above it. */
.step__of {
  padding-left: 30px;
}
.step__rounds {
  width: 64px;
  margin-left: auto;
  text-align: right;
}
</style>
