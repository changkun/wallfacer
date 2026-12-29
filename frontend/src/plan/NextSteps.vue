<script setup lang="ts">
// What the plan shows while no spec is open: what a person can go on with, each with the step
// itself. A row opens what it names.
import { computed, reactive } from 'vue';
import type { GraphNode } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW_SPEC } from '../chat/commands';
import { plural } from '../lib/format';
import { CHAT, taskLink } from '../lib/links';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { mainActionFor, TASK_ACTIONS, useTaskActions } from '../task/actions';
import { usePageHeading } from '../ui/bar';
import LoadState from '../ui/LoadState.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { nextSteps, stateOf } from './map/graph';
import { SPEC_ACTIONS, specActionsOf, useSpecSteps } from './map/specActions';
import { useGraph } from './map/useGraph';
import { useSpecLink } from './useSpecLink';

const props = defineProps<{ withoutSpecs: boolean }>();

const FEW = 6;
const chat = useChatWindowStore();
const specs = useSpecStore();
const tasks = useTaskStore();
const link = useSpecLink();
const taskActions = useTaskActions();
const specSteps = useSpecSteps();
const { answer, graph } = useGraph();

interface Step { node: GraphNode; to: ReturnType<typeof taskLink>; label?: string; run?: () => void }

function stepOf(node: GraphNode): Step {
  if (node.kind === 'spec') {
    const spec = specs.find(node.ref, node.workspace);
    const what = specActionsOf(node)[0];
    return { node, to: link(node.ref, node.workspace), ...(spec && { label: SPEC_ACTIONS[what].label, run: () => { void specSteps.run(spec, what); } }) };
  }
  const task = tasks.find(node.ref)!;
  const what = mainActionFor(task)!;
  // Whether work is good is seen in the task, and is not decided from a list.
  return { node, to: taskLink(task.id), ...(what !== 'done' && { label: TASK_ACTIONS[what].label, run: () => { void taskActions.run(task, what); } }) };
}

const groups = computed(() => {
  const steps = nextSteps(graph.value, tasks.find).map(({ node }) => stepOf(node));
  const ready = ({ node }: Step) => node.kind === 'task' && node.status === 'backlog';
  return [
    { name: 'Waiting for you', steps: steps.filter((s) => s.node.kind === 'task' && !ready(s)) },
    { name: 'Ready to start', steps: steps.filter(ready) },
    { name: 'Specs in progress', steps: steps.filter((s) => s.node.kind === 'spec') },
  ].filter((g) => g.steps.length);
});
const all = reactive(new Set<string>());
/** With nothing to go on with, a workspace without specs has only how to begin. */
const headed = computed(() => !props.withoutSpecs || groups.value.length > 0);
usePageHeading(() => headed.value);
</script>

<template>
  <main class="next">
    <h1 v-if="headed">Next steps</h1>
    <LoadState :of="answer" failed="The next steps could not be loaded." :is-empty="() => !groups.length && !withoutSpecs">
      <template #empty>
        <p class="next__none">Nothing to do. <RouterLink class="link" :to="CHAT">Plan in the chat</RouterLink></p>
      </template>
      <section v-for="{ name, steps } in groups" :key="name" :aria-label="name">
        <h2>{{ name }}</h2>
        <ul>
          <li v-for="{ node, to, label, run } in all.has(name) ? steps : steps.slice(0, FEW)" :key="node.id" class="next__row">
            <StateGlyph :glyph="stateOf(node.status).glyph" :share="stateOf(node.status).share" label="" />
            <RouterLink class="next__name" :to="to">{{ node.label }}</RouterLink>
            <span class="next__state">{{ stateOf(node.status).label }}</span>
            <span class="next__step"><button v-if="label" type="button" class="btn quiet" :disabled="taskActions.busy({ id: node.ref }) || specSteps.busy()" @click="run?.()">{{ label }}</button></span>
          </li>
        </ul>
        <button v-if="steps.length > FEW && !all.has(name)" type="button" class="btn quiet next__more" @click="all.add(name)">Show {{ plural(steps.length - FEW, 'more', 'more') }}</button>
      </section>
      <div v-if="withoutSpecs" class="next__first">
        <p>A spec describes a feature for agents to build.</p>
        <button type="button" class="btn" @click="chat.begin({ text: NEW_SPEC })">New spec</button>
      </div>
    </LoadState>
  </main>
</template>

<style scoped>
.next {
  max-width: 760px;
  padding: 24px 28px 40px;
}
h1 {
  margin: 0;
  font-size: var(--fs-2xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
}
h2 {
  margin: 20px 0 2px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
.next__row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 36px;
  margin: 0 -10px;
  padding: 0 4px 0 10px;
  border-radius: var(--r-sm);
}
.next__row:hover {
  background: var(--bg-hover);
}
.next__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  color: var(--ink);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* The row is one press on what it names. */
.next__name::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--r-sm);
}
.next__name:focus-visible {
  outline: none;
}
.next__name:focus-visible::after {
  outline: 2px solid var(--focus-ring);
}
.next__state {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.next__step {
  position: relative;
  display: flex;
  justify-content: flex-end;
  width: 76px;
}
.next__more {
  margin-left: 7px;
}
.next__first {
  max-width: 56ch;
  margin-top: 16px;
}
.next__first > p {
  margin: 0 0 12px;
  line-height: 1.5;
  color: var(--ink-2);
}
.next__none {
  margin: 12px 0 0;
  color: var(--ink-3);
}
</style>
