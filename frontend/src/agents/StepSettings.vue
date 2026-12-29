<script setup lang="ts">
// The agent that is chosen on the drawing of a workflow: what it is good at, and what can be
// said about it there. It is when it works, what it gets, whether it judges the work, and what
// happens when it fails.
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
const judged = computed(() => before.value.find((s) => s.agent === props.step.backTo));

const change = (to: Partial<Step>) => { stages.value = changedStep(stages.value, slug.value, to); };
const move = (by: -1 | 1) => { stages.value = moved(stages.value, slug.value, by); };
const canMove = (by: -1 | 1) => !!beside.value.length || !stages.value.at(by < 0 ? 0 : -1)!.some((s) => s.agent === slug.value);
</script>

<template>
  <section class="card step" :aria-label="`${nameOf(step)} in this workflow`">
    <header class="step__head">
      <h2>{{ nameOf(step) }}</h2>
      <RouterLink v-if="agent" class="reach link" :to="agentLink(slug)">Open the agent</RouterLink>
      <span v-if="!builtin" class="step__tools">
        <template v-if="inOrder">
          <button type="button" class="icon-btn sm" aria-label="Earlier" title="Earlier" :disabled="!canMove(-1)" @click="move(-1)"><AppIcon name="back" :size="13" /></button>
          <button type="button" class="icon-btn sm" aria-label="Later" title="Later" :disabled="!canMove(1)" @click="move(1)"><AppIcon name="forward" :size="13" /></button>
        </template>
        <button v-else-if="!isFirst" type="button" class="btn quiet" @click="stages = leading(stages, slug)">Make it the first</button>
        <button type="button" class="btn quiet" @click="stages = removed(stages, slug)">Take out</button>
      </span>
    </header>
    <p v-if="agent?.description">{{ agent.description }}</p>

    <p v-if="builtin && judged">Sends the work back to {{ nameOf(judged) }} when it is not good enough, at most {{ step.atMost }} times.</p>
    <div v-else-if="!builtin && inOrder" class="step__rows">
      <div v-if="before.length" class="step__row">
        <span>Gets the task and</span>
        <AppSelect
          :model-value="step.from" :options="[{ value: '', label: 'every answer before it' }, ...before.map((s) => ({ value: s.agent, label: `the answer of ${nameOf(s)}` }))]"
          aria-label="What it gets with the task" small @update:model-value="change({ from: $event })"
        />
      </div>
      <AppSwitch
        v-if="together.length" :on="!!beside.length" :label="`Works at the same time as ${together.map(nameOf).join(' and ')}`"
        @change="stages = $event ? joined(stages, slug) : moved(stages, slug, 1)"
      />
      <div v-if="before.length" class="step__row">
        <AppSwitch :on="!!step.backTo" label="Sends the work back when it is not good enough" @change="change({ backTo: $event ? before.at(-1)!.agent : '' })" />
        <template v-if="step.backTo">
          <span>to</span>
          <AppSelect
            :model-value="step.backTo" :options="before.map((s) => ({ value: s.agent, label: nameOf(s) }))" aria-label="Who gets the work again" small
            @update:model-value="change({ backTo: $event })"
          />
          <label>at most <input
            type="number" class="field step__times" min="1" :max="MOST_ROUNDS" step="1" aria-label="How often at most" :value="step.atMost"
            @input="change({ atMost: ($event.target as HTMLInputElement).valueAsNumber })"
          > times</label>
        </template>
      </div>
      <AppSwitch :on="step.optional" label="The work goes on when it fails" @change="change({ optional: $event })" />
    </div>
  </section>
</template>

<style scoped>
.step {
  padding: 12px 16px;
  font-size: var(--fs-base);
}
.step__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 12px;
  min-height: 28px;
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
.step > p {
  max-width: 78ch;
  margin: 2px 0 0;
  line-height: 1.5;
  color: var(--ink-2);
}
.step__rows {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  margin-top: 8px;
}
.step__rows > * {
  min-height: 28px;
}
.step__row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0 8px;
}
.step__times {
  display: inline-block;
  width: 56px;
  min-height: max(24px, var(--touch));
  margin: 0 2px;
}
</style>
