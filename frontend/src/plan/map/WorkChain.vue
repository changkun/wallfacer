<script setup lang="ts">
// The work in the order in which it goes on. A row has the state, what holds it up or why it
// waits, and the next step; a line leads from it to what comes after it. A press on a row opens
// what it names, or selects it where the map is beside the rows.
import { computed } from 'vue';
import { t } from '../../i18n';
import PullLink from '../../landing/PullLink.vue';
import { currentPulls, type TaskPullRef } from '../../landing/pulls';
import { taskLink } from '../../lib/links';
import type { Tone } from '../../lib/labels';
import { useNow } from '../../lib/useNow';
import { useSpecStore } from '../../stores/specs';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useTaskStore } from '../../stores/tasks';
import { useTaskActions } from '../../task/actions';
import { reasonOf } from '../../task/now';
import StateGlyph from '../../ui/StateGlyph.vue';
import { urgency } from '../next';
import { useSpecSteps } from '../steps';
import { useSpecLink } from '../useSpecLink';
import { chainOf, type Link } from './chain';
import type { Graph } from './graph';

const props = defineProps<{
  graph: Graph;
  /** The part of it that is shown. */
  shown: Graph;
  /** Which row is selected. Without it, a row leads to the page of what it names. */
  selected?: string | null;
}>();
const emit = defineEmits<{ select: [id: string] }>();

const specs = useSpecStore();
const tasks = useTaskStore();
const workspace = useOpenWorkspaceStore();
const now = useNow();
const link = useSpecLink();
const taskActions = useTaskActions();
const { actions, steps, nextOf } = useSpecSteps();

interface Does { label: string; hint?: string; merges?: boolean; busy: boolean; run: () => void }
interface Row { reason: string; tone?: Tone; step?: Does; pulls?: TaskPullRef[] }

const blockedBy = ({ node, after }: Link) => (after.length ? t('Blocked by {0}', after.map((n) => n.label).join(t(', '))) : props.graph.blocked.has(node.id) ? t('Blocked') : '');

function ofSpec(at: Link): Row {
  const spec = specs.find(at.node.ref, at.node.workspace);
  const next = spec ? nextOf(spec) : null;
  const step = spec && urgency(spec, next) !== undefined ? steps[next!.step!] : undefined;
  return {
    reason: blockedBy(at) || next?.reason || at.node.state.label,
    step: step && { label: step.label, hint: step.hint, busy: actions.busy(), run: () => { void step.run(spec!); } },
  };
}
function ofTask(at: Link): Row {
  const task = tasks.find(at.node.ref);
  const held = blockedBy(at);
  if (held || !task) return { reason: held || at.node.state.label };
  const why = at.node.part === 'waiting' ? reasonOf(task, now.value, workspace.state?.workspace.turns_alone ?? 0) : undefined;
  const what = taskActions.main(task);
  const named = what && taskActions.named(task, what);
  return {
    reason: why?.text ?? at.node.state.label, tone: why?.tone, pulls: currentPulls(task),
    step: named ? { label: named.label, hint: named.title, merges: named.merges, busy: taskActions.busy(task), run: () => { void taskActions.run(task, what); } } : undefined,
  };
}

const rows = computed(() => {
  const there = new Set(props.shown.nodes.map((n) => n.id));
  const links = chainOf(props.graph).filter(({ node }) => there.has(node.id));
  return links.map((at, i) => ({
    ...at, ...(at.node.kind === 'spec' ? ofSpec(at) : ofTask(at)),
    to: at.node.kind === 'spec' ? link(at.node.ref, at.node.workspace) : taskLink(at.node.ref),
    follows: links[i - 1]?.first === at.first, leads: links[i + 1]?.first === at.first,
  }));
});
</script>

<template>
  <ol class="chain even-steps" aria-label="Specs and tasks in their order">
    <li v-for="{ node, reason, tone, step, pulls, to, follows, leads } in rows" :key="node.id" class="chain__row" :class="{ 'chain__row--follows': follows, 'chain__row--leads': leads, 'chain__row--on': node.id === selected }">
      <StateGlyph class="chain__state" :glyph="node.state.glyph" :share="node.state.share" :away="node.archived" :label="node.state.label" />
      <div class="chain__words">
        <button v-if="selected !== undefined" type="button" class="chain__name" :title="node.label" :aria-pressed="node.id === selected" @click="emit('select', node.id)">{{ node.label }}</button>
        <RouterLink v-else class="chain__name" :to="to" :title="node.label">{{ node.label }}</RouterLink>
        <span class="chain__why" :class="tone && `chain__why--${tone}`">{{ reason }} <PullLink v-for="pull in pulls" :key="pull.id" :pull="pull" /></span>
      </div>
      <button v-if="step" type="button" class="btn quiet lead chain__step" :class="{ merges: step.merges }" :title="step.hint" :aria-label="t('{0} “{1}”', step.label, node.label)" :disabled="step.busy" @click="step.run">{{ step.label }}</button>
    </li>
  </ol>
</template>

<style scoped>
.chain {
  --state: 16px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.chain__row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 7px 4px 7px 10px;
  border-radius: var(--r-sm);
}
.chain__row:hover {
  background: var(--bg-hover);
}
.chain__row--on {
  background: var(--bg-active);
}
.chain__state {
  align-self: flex-start;
  flex: none;
  margin-top: 2px;
}
/* From one mark to the next. */
.chain__row--follows::before,
.chain__row--leads::after {
  content: '';
  position: absolute;
  left: calc(10px + var(--state) / 2);
  width: 1px;
  background: var(--rule-2);
}
.chain__row--follows::before {
  top: 0;
  height: 6px;
}
.chain__row--leads::after {
  top: calc(12px + var(--state));
  bottom: -2px;
}
.chain__words {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  line-height: 20px;
}
.chain__name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  padding: 0;
  border: none;
  background: none;
  color: var(--ink);
  font: inherit;
  line-height: inherit;
  text-align: left;
  text-decoration: none;
  cursor: pointer;
}
/* The row is one press on what it names. */
.chain__name::after {
  content: '';
  position: absolute;
  inset: 0;
  border-radius: var(--r-sm);
}
.chain__name:focus-visible {
  outline: none;
}
.chain__name:focus-visible::after {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
/* What holds the work up is never cut off. */
.chain__why {
  overflow-wrap: anywhere;
  font-size: var(--fs-sm);
  line-height: 18px;
  color: var(--ink-3);
}
.chain__why--err {
  color: var(--err-ink);
}
.chain__why--warn {
  color: var(--warn-ink);
}
.chain__step {
  position: relative;
  flex: none;
}
</style>
