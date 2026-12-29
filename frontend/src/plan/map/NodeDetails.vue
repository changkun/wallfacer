<script setup lang="ts">
// The selected spec or task: its state, what it depends on, and what can be
// done with it. Mounted for one node at a time.
import { computed } from 'vue';
import type { GraphNode, TaskRecord } from '../../api/types';
import { useNow } from '../../lib/useNow';
import { nextRun, timesText, useRoutineActions } from '../../routines/schedule';
import { useRulesStore } from '../../rules/rules';
import type { Spec } from '../../stores/specs';
import { useTaskStore } from '../../stores/tasks';
import { mainActionFor, TASK_ACTIONS, useTaskActions, type TaskAction } from '../../task/actions';
import { loadPulls } from '../../task/pull';
import AppIcon from '../../ui/AppIcon.vue';
import AppMenu from '../../ui/AppMenu.vue';
import AppSwitch from '../../ui/AppSwitch.vue';
import { useResource } from '../../ui/resource';
import { around, stateOf, type Graph } from './graph';
import { SPEC_ACTIONS, specActionsOf, useSpecSteps } from './specActions';

const props = defineProps<{
  node: GraphNode;
  graph: Graph;
  /** The spec of the node, once the specs are loaded. */
  spec?: Spec;
}>();
const emit = defineEmits<{ select: [id: string]; open: []; plan: []; changed: [] }>();

const tasks = useTaskStore();
const now = useNow();
const rules = useRulesStore();
const state = computed(() => stateOf(props.node.status));
const links = computed(() => around(props.graph, props.node.id));

const steps = useSpecSteps();
const specActions = computed(() => (props.node.kind === 'spec' ? specActionsOf(props.node) : []));

// Archived tasks are in the graph and not among those of the board.
const task = computed<TaskRecord | null>(() => (props.node.kind === 'task' ? tasks.find(props.node.ref) ?? null : null));
if (props.node.kind === 'task') tasks.load(props.node.ref).catch(() => { /* Then nothing is offered for it. */ });
const taskActions = useTaskActions();
const main = computed(() => (task.value ? mainActionFor(task.value) : null));
const rest = computed(() => (task.value ? taskActions.offered(task.value) : []).filter((a) => a !== main.value)
  .map((id) => ({ id, label: TASK_ACTIONS[id].label, icon: TASK_ACTIONS[id].icon, danger: TASK_ACTIONS[id].danger })));
async function act(what: TaskAction) {
  if (task.value && await taskActions.run(task.value, what)) emit('changed');
}
const routine = useRoutineActions();

// Pull requests are an extra: without GitHub there are none, and no message.
const pulls = useResource(async (signal) => (task.value?.branch_name ? (await loadPulls(props.node.ref, signal)).repositories : []), {
  reloadOn: [() => task.value?.branch_name, () => task.value?.status],
});
const shownPulls = computed(() => (pulls.data.value?.some((of) => of.pull_request) ? pulls.data.value : []));
</script>

<template>
  <section class="card node">
    <p class="node__state"><span class="node__dot" :class="{ 'node__dot--task': node.kind === 'task' }" :style="{ background: state.color }" /> {{ node.kind === 'spec' ? 'Spec' : 'Task' }}<template v-if="node.status !== 'routine'"> · {{ state.label }}</template><template v-else> that repeats</template><template v-if="node.archived && node.status !== 'archived'">, archived</template></p>
    <h2 class="node__name">{{ node.label }}</h2>
    <p v-if="task && node.status === 'routine'" class="node__quiet">{{ timesText(task) }}. {{ nextRun(task, now, rules.against('autoimplement')) }}.</p>
    <p v-else-if="graph.blocked.has(node.id)" class="node__quiet">It waits for work that is not done.</p>
    <p v-for="of in shownPulls" :key="of.repository" class="node__quiet">
      <template v-if="of.pull_request">
        <a class="link" :href="of.pull_request.html_url" target="_blank" rel="noopener">Pull request #{{ of.pull_request.number }} <AppIcon name="external" :size="11" /></a>
        <template v-if="shownPulls.length > 1"> in {{ of.repository }}</template> is {{ of.pull_request.state }}.
      </template>
      <template v-else-if="of.unknown">The pull request in {{ of.repository }} could not be looked up.</template>
      <template v-else>There is no pull request in {{ of.repository }}.</template>
    </p>

    <div class="node__actions">
      <template v-if="node.kind === 'spec'">
        <button
          v-for="(a, i) in specActions" :key="a" type="button" class="btn" :class="i === 0 && (a === 'dispatch' || a === 'validate') ? 'sm' : 'quiet'"
          :title="SPEC_ACTIONS[a].title" :disabled="!spec || steps.busy()" @click="steps.run(spec!, a)"
        >{{ SPEC_ACTIONS[a].label }}</button>
        <button type="button" class="btn quiet" title="Read it here" @click="emit('open')">Open</button>
      </template>
      <template v-else-if="task">
        <button v-if="main" type="button" class="btn sm" :title="TASK_ACTIONS[main].title" :disabled="taskActions.busy(task)" @click="act(main)">{{ TASK_ACTIONS[main].label }}</button>
        <template v-if="task.kind === 'routine'">
          <button type="button" class="btn sm" title="Make a task of it now" :disabled="routine.busy(task)" @click="routine.runNow(task)">Run now</button>
          <AppSwitch :on="!!task.routine_enabled" label="On schedule" :busy="routine.busy(task)" @change="routine.schedule(task, { enabled: $event })" />
        </template>
        <button type="button" class="btn quiet" @click="emit('open')">Open</button>
        <AppMenu v-if="rest.length" :items="rest" label="More for this task" button-class="icon-btn sm" :disabled="taskActions.busy(task)" @select="act" />
      </template>
    </div>

    <dl v-if="links.length" class="node__links">
      <template v-for="group in links" :key="group.label">
        <dt>{{ group.label }}</dt>
        <dd v-for="n in group.nodes" :key="n.id">
          <button type="button" class="node__link" @click="emit('select', n.id)">
            <span class="node__dot" :class="{ 'node__dot--task': n.kind === 'task' }" :style="{ background: stateOf(n.status).color }" />
            <span class="node__link-name">{{ n.label }}</span><span class="node__quiet">{{ stateOf(n.status).label }}</span>
          </button>
        </dd>
      </template>
    </dl>
  </section>
</template>

<style scoped>
.node {
  padding: 12px 14px;
}
.node__state {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0 0 4px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.node__dot {
  flex: none;
  width: 9px;
  height: 9px;
  border-radius: calc(var(--r-xs) / 3);
}
.node__dot--task {
  border-radius: 50%;
}
.node__name {
  margin: 0;
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
  line-height: 1.35;
  overflow-wrap: anywhere;
}
.node__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
p.node__quiet {
  margin-top: 4px;
}
.node__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 10px;
}
.node__links {
  margin: 12px 0 0;
  font-size: var(--fs-sm);
}
.node__links dt {
  margin-top: 8px;
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.node__links dd {
  margin: 0;
}
.node__link {
  display: flex;
  align-items: center;
  gap: 7px;
  width: calc(100% + 12px);
  margin: 0 -6px;
  padding: 4px 6px;
  border: none;
  border-radius: var(--r-xs);
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.node__link:hover {
  background: var(--bg-hover);
}
.node__link-name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
