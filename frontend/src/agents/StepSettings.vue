<script setup lang="ts">
// The settings of an agent in a workflow, below its row: what it has when it is not one of the
// person's own, when it works, what it gets, whether it judges the work, and what happens when it fails.
import { computed, nextTick } from 'vue';
import type { Agent } from '../api/types';
import { agentLink } from '../lib/links';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import WorkSource from './WorkSource.vue';
import { agentOf, besides, changedStep, joined, leading, MOST_ROUNDS, moved, removed, sourcesFor, stageBefore, type Coordination, type Step } from './workflow';

const props = defineProps<{
  step: Step;
  /** Its definition, if there still is one. */
  agent?: Agent;
  how: Coordination;
  /** The workflow cannot be changed, so there is only what the agent is. */
  fixed?: boolean;
}>();
const stages = defineModel<Step[][]>({ required: true });

const slug = computed(() => props.step.agent);
const inOrder = computed(() => props.how === 'sequence' && !props.fixed);
const isFirst = computed(() => stages.value[0][0].agent === slug.value);
const before = computed(() => sourcesFor(stages.value, slug.value));
const beside = computed(() => besides(stages.value, slug.value));
/** Those that it works with now, or could. */
const together = computed(() => (beside.value.length ? beside.value : stageBefore(stages.value, slug.value)));
const parallel = computed(() => `Parallel with ${together.value.map(agentOf).join(' and ')}`);

/** What it gets: '' for the task and all results, a short name for one of them, and this for none. No short name has a slash. */
const TASK_ONLY = '/';
const input = computed(() => (props.step.taskOnly ? TASK_ONLY : before.value.some((s) => s.agent === props.step.from) ? props.step.from : ''));
const inputs = computed(() => [
  { value: '', label: 'All' }, ...before.value.map((s) => ({ value: s.agent, label: agentOf(s) })), { value: TASK_ONLY, label: 'Task' },
]);

const rounds = Array.from({ length: MOST_ROUNDS }, (_, i) => ({ value: i + 1, label: String(i + 1) }));

const change = (to: Partial<Step>) => { stages.value = changedStep(stages.value, slug.value, to); };
// When one that judges the work fails, the run ends. Otherwise the work would go on as if it had passed.
const judge = (on: boolean) => change(on ? { backTo: before.value.at(-1)!.agent, optional: false } : { backTo: '' });
/** The row goes along, and the focus with it: a person can press again, or go back from the end. */
async function move(by: -1 | 1, e: Event) {
  const button = e.currentTarget as HTMLButtonElement;
  stages.value = moved(stages.value, slug.value, by);
  await nextTick();
  (button.disabled ? button.parentElement!.querySelector<HTMLElement>('button:not(:disabled)') : button)?.focus();
}
const canMove = (by: -1 | 1) => !!beside.value.length || !stages.value.at(by < 0 ? 0 : -1)!.some((s) => s.agent === slug.value);
</script>

<template>
  <div class="rows step" role="group" :aria-label="agentOf(step)">
    <WorkSource v-if="agent?.builtin" />
    <template v-if="inOrder">
      <div v-if="before.length" class="row">
        <span class="row-main row-title" title="The task is always included">Input</span>
        <span class="row-end"><AppSelect :model-value="input" :options="inputs" aria-label="Input" small @update:model-value="change($event === TASK_ONLY ? { from: '', taskOnly: true } : { from: $event, taskOnly: false })" /></span>
      </div>
      <div v-if="together.length" class="row">
        <span class="row-main row-title" :title="parallel">Parallel</span>
        <AppSwitch class="row-end" :on="!!beside.length" :label="parallel" hide-label @change="stages = $event ? joined(stages, slug) : moved(stages, slug, 1)" />
      </div>
      <template v-if="before.length">
        <div class="row">
          <span class="row-main row-title" title="Until the work passes">Send back</span>
          <AppSwitch class="row-end" :on="!!step.backTo" label="Send back" hide-label @change="judge" />
        </div>
        <template v-if="step.backTo">
          <div class="row step__of">
            <span class="row-main row-title">To</span>
            <span class="row-end"><AppSelect :model-value="step.backTo" :options="before.map((s) => ({ value: s.agent, label: agentOf(s) }))" aria-label="Send back to" small @update:model-value="change({ backTo: $event })" /></span>
          </div>
          <div class="row step__of">
            <span class="row-main row-title" title="How often it can send the work back">Rounds</span>
            <span class="row-end"><AppSelect :model-value="step.atMost" :options="rounds" aria-label="Rounds" small @update:model-value="change({ atMost: $event })" /></span>
          </div>
        </template>
      </template>
      <div v-if="!step.backTo || step.optional" class="row">
        <span class="row-main row-title" title="The workflow continues when this agent fails">Optional</span>
        <AppSwitch class="row-end" :on="step.optional" label="Optional" hide-label @change="change({ optional: $event })" />
      </div>
    </template>
    <div v-if="!fixed" class="row step__tools">
      <RouterLink v-if="agent && !agent.builtin" class="btn quiet at-edge" :to="agentLink(slug)" aria-label="Open agent">Open</RouterLink>
      <span class="row-end">
        <template v-if="inOrder">
          <button type="button" class="icon-btn sm" aria-label="Move earlier" title="Move earlier" :disabled="!canMove(-1)" @click="move(-1, $event)"><AppIcon name="up" :size="13" /></button>
          <button type="button" class="icon-btn sm" aria-label="Move later" title="Move later" :disabled="!canMove(1)" @click="move(1, $event)"><AppIcon name="down" :size="13" /></button>
        </template>
        <button v-else-if="!isFirst" type="button" class="btn quiet" @click="stages = leading(stages, slug)">Make first</button>
        <button type="button" class="btn quiet" @click="stages = removed(stages, slug)">Remove</button>
      </span>
    </div>
  </div>
</template>

<style scoped>
.step {
  border-top: 1px solid var(--rule);
}
/* Its words begin where the name of the agent does. */
.step > :deep(.row) {
  padding-left: 48px;
}
.step .row-end {
  min-width: 0;
  font-size: var(--fs-base);
}
/* What belongs to the switch above it. */
.step > .step__of {
  padding-left: 64px;
}
/* The last words end where the switches do. */
.step__tools .btn:last-child {
  margin-right: calc(-1 * var(--beside));
}
@media (max-width: 720px) {
  .step > :deep(.row) {
    padding-left: 14px;
  }
  .step > .step__of {
    padding-left: 30px;
  }
}
</style>
