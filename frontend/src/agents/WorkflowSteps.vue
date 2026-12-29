<script setup lang="ts">
// A workflow as a list from top to bottom: the task, who works on it one after the other, and
// the person who gets it. Those that work at the same time share a place. The settings of an
// agent open in its row, and one can be put in between any two.
import { computed, ref } from 'vue';
import type { Agent } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import EndMark from './EndMark.vue';
import type { AgentState } from './run';
import StepAdd from './StepAdd.vue';
import StepRow from './StepRow.vue';
import StepSettings from './StepSettings.vue';
import { added, agentOf, legsOf, wayBack, type Coordination, type Leg, type Step } from './workflow';

const props = defineProps<{
  how: Coordination;
  /** Those that can be in a workflow. */
  agents: ReadonlyMap<string, Agent>;
  /** It comes with Wallfacer and cannot be changed. */
  builtin?: boolean;
  /** How the agents did in the run that is shown. */
  states?: Record<string, AgentState>;
}>();
const stages = defineModel<Step[][]>({ required: true });

const legs = computed(() => legsOf(stages.value, props.how));
const offered = computed(() => [...props.agents.values()].filter((a) => !stages.value.flat().some((s) => s.agent === a.slug)));
const add = (agent: string, at: number) => { stages.value = added(stages.value, props.agents.get(agent)!, at); };

/** One that comes with Wallfacer has a single step, and shows at once what that is. */
const open = ref(props.builtin ? stages.value[0]?.[0]?.agent ?? '' : '');
const opened = (leg: Leg) => leg.steps.find((s) => s.agent === open.value);
const toggle = (agent: string) => { open.value = open.value === agent ? '' : agent; };
/** Where an agent that is put in before this place comes. In a fixed order each has its stage. */
const canAddAt = (at: number) => !props.builtin && (props.how === 'sequence' || at === legs.value.length);
const placeAt = (at: number) => (props.how === 'sequence' ? at : stages.value.length);
const backs = (leg: Leg) => leg.steps.flatMap((s) => {
  const back = wayBack(s, stages.value, props.how);
  return back ? [leg.steps.length > 1 ? `${agentOf(s)} · ${back}` : back] : [];
});
</script>

<template>
  <ol class="steps">
    <li class="steps__end"><EndMark of="task" /> Task</li>
    <template v-for="(leg, i) in legs" :key="leg.steps[0].agent">
      <li class="steps__between"><StepAdd v-if="canAddAt(i)" :agents="offered" @add="add($event, placeAt(i))" /></li>
      <li>
        <div class="steps__beside">
          <StepRow
            v-for="s in leg.steps" :key="s.agent" :step="s" :agent="agents.get(s.agent)" :open="open === s.agent" :shares="leg.steps.length > 1"
            :state="states?.[s.agent]" @toggle="toggle(s.agent)"
          />
        </div>
        <p v-for="back in backs(leg)" :key="back" class="steps__back"><AppIcon name="up" :size="13" /> {{ back }}</p>
        <StepSettings v-if="opened(leg)" v-model="stages" :step="opened(leg)!" :agent="agents.get(open)" :how="how" :fixed="builtin" />
      </li>
    </template>
    <li class="steps__between"><StepAdd v-if="canAddAt(legs.length)" :agents="offered" :first="!legs.length" @add="add($event, placeAt(legs.length))" /></li>
    <li class="steps__end"><EndMark of="you" /> You</li>
  </ol>
</template>

<style scoped>
.steps {
  margin: 0;
  padding: 0;
  list-style: none;
}
.steps__end {
  display: flex;
  align-items: center;
  gap: var(--gap-inline);
  min-height: 28px;
  padding: 0 14px;
}
/* The line from one to the next is below their marks, and leaves the middle to the button there. */
.steps__between {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 12px;
  padding-left: 26px;
}
.steps__between > :deep(.icon-btn) {
  translate: -50%;
}
.steps__between::before {
  content: '';
  position: absolute;
  inset: 0 auto 0 25.5px;
  width: 1px;
  background: var(--rule-2);
}
.steps__between:has(> button) {
  min-height: max(32px, var(--touch));
}
.steps__between:has(> button)::before {
  background: linear-gradient(var(--rule-2) calc(50% - 9px), transparent 0 calc(50% + 9px), var(--rule-2) 0);
}
/* The first one is added with a button of words, which begins where the marks do. */
.steps__between:has(> .btn) {
  min-height: calc(var(--h-control) + 12px);
  padding-left: 14px;
}
.steps__between:has(> .btn)::before {
  display: none;
}
/* Those that work at the same time are beside each other, or below each other without a line. */
.steps__beside {
  display: flex;
  flex-wrap: wrap;
}
.steps__beside > :deep(*) {
  flex: 1 1 220px;
}
.steps__back {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0;
  padding: 0 14px 6px calc(14px + 24px + var(--gap-inline));
  color: var(--ink-3);
  line-height: 1.35;
}
</style>
