<script setup lang="ts">
// The selected spec or task: its state, what it depends on, and what can be
// done with it. Mounted for one node at a time.
import { computed } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { PullState } from '../../api/types.gen';
import { t } from '../../i18n';
import { useNow } from '../../lib/useNow';
import { nextRun, timesText, useRoutineActions } from '../../routines/schedule';
import { useRulesStore } from '../../rules/rules';
import { useSpecStore, type Spec } from '../../stores/specs';
import { useTaskStore } from '../../stores/tasks';
import { useTaskActions, type TaskAction } from '../../task/actions';
import { loadPulls } from '../../task/pull';
import AppIcon from '../../ui/AppIcon.vue';
import AppMenu from '../../ui/AppMenu.vue';
import AppSwitch from '../../ui/AppSwitch.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import { useResource } from '../../ui/resource';
import ChangedCode from '../ChangedCode.vue';
import { specMenu } from '../specMenu';
import { useSpecSteps } from '../steps';
import { around, kindOf, type Graph, type Node } from './graph';

const props = defineProps<{
  node: Node;
  graph: Graph;
  /** The spec of the node, once the specs are loaded. */
  spec?: Spec;
}>();
const emit = defineEmits<{ select: [id: string]; open: []; changed: [] }>();

const tasks = useTaskStore();
const now = useNow();
const rules = useRulesStore();
const links = computed(() => around(props.graph, props.node.id));
/** What it waits for is named below, unless it is not in the graph. */
const blockers = computed(() => links.value.some((group) => group.is === 'blockedBy'));

const specs = useSpecStore();
const { actions, steps, nextOf } = useSpecSteps();
const next = computed(() => (props.spec ? nextOf(props.spec) : null));
const changed = computed(() => (props.spec ? specs.changesOf(props.spec) : undefined));
const more = computed(() => specMenu(props.spec!, tasks.find(props.spec!.spec.dispatched_task_id ?? ''), actions));

// Archived tasks are in the graph and not among those of the board.
const task = computed<TaskRecord | null>(() => (props.node.kind === 'task' ? tasks.find(props.node.ref) ?? null : null));
if (props.node.kind === 'task') tasks.load(props.node.ref).catch(() => { /* Then nothing is offered for it. */ });
const taskActions = useTaskActions();
const main = computed(() => {
  const id = task.value && taskActions.main(task.value);
  return id && { id, ...taskActions.named(task.value!, id) };
});
const rest = computed(() => (task.value ? taskActions.menu(task.value, taskActions.offered(task.value).filter((a) => a !== main.value?.id)) : []));
async function act(what: TaskAction) {
  if (task.value && await taskActions.run(task.value, what)) emit('changed');
}
const routine = useRoutineActions();

// Pull requests are an extra: without GitHub there are none, and no message.
const pulls = useResource(async (signal) => (task.value?.branch_name ? (await loadPulls(props.node.ref, signal)).repositories : []), {
  reloadOn: [() => task.value?.branch_name, () => task.value?.status],
});
const PULL: Record<PullState, string> = { open: t('open'), closed: t('closed'), merged: t('merged') };
const shownPulls = computed(() => (pulls.data.value?.some((of) => of.pull_request) ? pulls.data.value : []));
</script>

<template>
  <section class="node">
    <p class="node__state"><StateGlyph :glyph="node.state.glyph" :share="node.state.share" :away="node.archived" label="" :size="14" /> {{ kindOf(node) }}<template v-if="node.status !== 'routine'"> · {{ node.state.label }}</template><template v-if="node.archived && node.status !== 'archived'">, archived</template></p>
    <h2 class="node__name">{{ node.label }}</h2>
    <p v-if="task && node.status === 'routine'" class="node__quiet">{{ t('{0}. {1}.', timesText(task), nextRun(task, now, rules.against('autoimplement'))) }}</p>
    <p v-else-if="graph.blocked.has(node.id) && !blockers" class="node__quiet">Blocked by unfinished work.</p>
    <p v-if="next?.reason" class="node__quiet">{{ next.reason }}</p>
    <p v-if="spec && changed" class="node__changed"><ChangedCode :spec="spec" :of="changed" /></p>
    <p v-for="of in shownPulls" :key="of.repository" class="node__quiet">
      <template v-if="of.pull_request">
        <a class="link" :href="of.pull_request.html_url" target="_blank" rel="noopener">Pull request #{{ of.pull_request.number }} <AppIcon name="external" :size="11" /></a>
        <template v-if="shownPulls.length > 1"> in {{ of.repository }}</template> is <span class="node__pull" :class="`node__pull--${of.pull_request.state}`">{{ PULL[of.pull_request.state] }}</span>.
      </template>
      <template v-else-if="of.unknown">The pull request in {{ of.repository }} could not be looked up.</template>
      <template v-else>There is no pull request in {{ of.repository }}.</template>
    </p>

    <div class="node__actions">
      <template v-if="node.kind === 'spec'">
        <template v-if="spec">
          <button v-if="next?.step" type="button" class="btn sm" :title="steps[next.step].hint" :disabled="actions.busy()" @click="steps[next.step].run(spec)">{{ steps[next.step].label }}</button>
          <button v-if="next?.other" type="button" class="btn quiet lead" :title="steps[next.other].hint" :disabled="actions.busy()" @click="steps[next.other].run(spec)">{{ steps[next.other].label }}</button>
        </template>
        <button type="button" class="btn quiet" :class="{ 'at-edge': !next?.step && !next?.other }" @click="emit('open')">Open</button>
        <AppMenu v-if="spec && more.items.length" :items="more.items" label="More actions" button-class="icon-btn sm" :disabled="actions.busy()" @select="more.run" />
      </template>
      <template v-else-if="task">
        <button v-if="main" type="button" class="btn sm" :class="{ merges: main.merges }" :title="main.title" :disabled="taskActions.busy(task)" @click="act(main.id)">{{ main.label }}</button>
        <template v-if="task.kind === 'routine'">
          <button type="button" class="btn sm" :disabled="routine.busy(task)" @click="routine.runNow(task)">Run</button>
          <AppSwitch :on="!!task.routine_enabled" label="Scheduled" :busy="routine.busy(task)" @change="routine.schedule(task, { enabled: $event })" />
        </template>
        <button type="button" class="btn quiet" :class="{ 'at-edge': !main && task.kind !== 'routine' }" @click="emit('open')">Open</button>
        <AppMenu v-if="rest.length" :items="rest" label="More actions" button-class="icon-btn sm" :disabled="taskActions.busy(task)" @select="act" />
      </template>
    </div>

    <dl v-if="links.length" class="node__links">
      <template v-for="group in links" :key="group.label">
        <dt>{{ group.label }}</dt>
        <dd v-for="n in group.nodes" :key="n.id">
          <button type="button" class="node__link" @click="emit('select', n.id)">
            <StateGlyph :glyph="n.state.glyph" :share="n.state.share" :away="n.archived" :label="n.state.label" :size="14" />
            <span class="node__link-name">{{ n.label }}</span>
          </button>
        </dd>
      </template>
    </dl>
  </section>
</template>

<style scoped>
.node {
  padding: 4px 10px 0;
}
.node__state {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 0 0 4px;
  color: var(--ink-3);
}
.node__name {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: 1.35;
  overflow-wrap: anywhere;
}
.node__quiet {
  margin: 0;
  color: var(--ink-3);
}
p.node__quiet {
  margin-top: 4px;
}
.node__pull--open {
  color: var(--ok-ink);
}
.node__pull--merged {
  color: var(--purple-ink);
}
.node__pull--closed {
  color: var(--err-ink);
}
/* Its words are on the edge of those above it. */
.node__changed {
  margin: 4px 0 0 calc(-1 * var(--beside));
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
  gap: 10px;
  width: calc(100% + 20px);
  min-height: var(--h-control);
  margin: 0 -10px;
  padding: 0 10px;
  border: none;
  border-radius: var(--r-sm);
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
