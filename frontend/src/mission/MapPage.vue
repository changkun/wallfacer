<script setup lang="ts">
// Mission Control: every spec and task of the workspace, in the order in which
// they depend on each other, and what the person can do next.
import { computed, ref, shallowRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import { api } from '../api/client';
import type { Graph as Answer, GraphNode, SpecTree } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { getStored, setStored } from '../lib/storage';
import { useSse } from '../lib/useSse';
import { useSpecLink } from '../plan/useSpecLink';
import { useConfigStore } from '../stores/config';
import { useSpecStore, type Spec } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import TaskDialog from '../task/open/TaskDialog.vue';
import { reason } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import { useDialogStore } from '../ui/dialog';
import LoadState from '../ui/LoadState.vue';
import PageFrame from '../ui/PageFrame.vue';
import { useResource } from '../ui/resource';
import { graphOf, narrowed, nextStep, stateOf, statesIn } from './graph';
import GraphCanvas from './GraphCanvas.vue';
import NodeDetails from './NodeDetails.vue';
import NodeList from './NodeList.vue';
import SpecDialog from './SpecDialog.vue';
import StateFilter from './StateFilter.vue';

const config = useConfigStore();
const tasks = useTaskStore();
const specs = useSpecStore();
const chat = useChatWindowStore();
const dialog = useDialogStore();
const router = useRouter();
const specLink = useSpecLink();

const archived = ref(false);
useSse({
  url: '/api/specs/stream',
  listeners: { snapshot: (data) => specs.applyTree(data as SpecTree) },
  onStaleRestart: () => { void specs.fetchTree(); },
});
void specs.fetchTree();
// The server works the graph out from the specs and the tasks. What the streams
// tell of them is a reason to ask again.
const answer = useResource((signal) => api<Answer>('GET', `/api/graph${archived.value ? '?archived=1' : ''}`, undefined, signal), {
  reloadOn: [
    archived, () => specs.tree.map((s) => [s.path, s.spec.title, s.spec.status, s.spec.dispatched_task_id, s.spec.depends_on].join()).join(),
    () => tasks.tasks.map((t) => [t.id, t.status, t.title, t.depends_on].join()).join(),
  ],
  forgetOn: [() => config.foldersKey],
});
const graph = computed(() => graphOf(answer.data.value ?? { nodes: [], edges: [], critical_path: [], blocked: [] }, tasks.find));
const states = computed(() => statesIn(graph.value));

// What is finished is of no use for what comes next, so it is hidden at first.
const HIDDEN = 'wallfacer-mission-hidden-states';
const hidden = ref(new Set((getStored(HIDDEN) ?? 'done,cancelled').split(',').filter(Boolean)));
function hide(next: Set<string>) {
  hidden.value = next;
  setStored(HIDDEN, [...next].join());
}
const toggle = (status: string) => hide(new Set(hidden.value.has(status) ? [...hidden.value].filter((s) => s !== status) : [...hidden.value, status]));
const showAllStates = () => hide(new Set());

const words = ref('');
const shown = computed(() => narrowed(graph.value, words.value, hidden.value));
const hiddenNodes = computed(() => states.value.filter((s) => hidden.value.has(s.status)));

const next = computed(() => graph.value.nodes.flatMap((node) => {
  const note = nextStep(node, graph.value, tasks.find);
  return note ? [{ node, note }] : [];
}).sort((a, b) => Number(a.node.kind === 'spec') - Number(b.node.kind === 'spec')));
const ready = computed(() => new Set(next.value.map((n) => n.node.id)));
const critical = computed(() => graph.value.critical.flatMap((id) => {
  const node = graph.value.nodes.find((n) => n.id === id);
  return node ? [{ node, note: stateOf(node.status).label }] : [];
}));

const selected = ref<string | null>(null);
const selectedNode = computed(() => graph.value.nodes.find((n) => n.id === selected.value) ?? null);

/** The graph does not name the folder of a spec, so it is the first that has the path. */
const specOf = (node: GraphNode) => (node.kind === 'spec' ? specs.find(node.ref) : undefined);
const openSpec = shallowRef<Spec | null>(null);
const openTaskId = ref<string | null>(null);
const openTask = computed(() => (openTaskId.value ? tasks.find(openTaskId.value) ?? null : null));
const tab = ref('');
async function open(node: GraphNode) {
  if (node.kind === 'spec') {
    openSpec.value = specOf(node) ?? null;
    if (!openSpec.value) await dialog.alert(specs.error || 'It is not among the specs any more.', 'The spec cannot be opened');
    return;
  }
  tab.value = '';
  openTaskId.value = node.ref;
  try {
    if (!await tasks.load(node.ref)) await dialog.alert('It was deleted.', 'The task cannot be opened');
  } catch (e) {
    await dialog.alert(reason(e), 'The task cannot be opened');
  }
}
const openById = (id: string) => { const node = graph.value.nodes.find((n) => n.id === id); if (node) void open(node); };
const plan = (path: string, folder?: string) => router.push(specLink(path, folder));
// The chat talks about the spec that has the focus.
function discuss(path: string, folder?: string) {
  openSpec.value = null;
  specs.focusSpec(path, folder);
  chat.show();
}

watch(() => config.foldersKey, (_now, before) => {
  selected.value = null;
  if (!before) return;
  specs.clear();
  void specs.fetchTree();
});
</script>

<template>
  <PageFrame title="Mission Control" description="The specs and tasks of this workspace, each after what it depends on." width="full">
    <template #actions>
      <div class="field-wrap mission__search">
        <AppIcon name="search" :size="14" />
        <input v-model="words" type="search" class="field" placeholder="Find by name" aria-label="Find by name" autocomplete="off" @keydown.escape.prevent="words = ''">
      </div>
      <label class="mission__option"><input v-model="archived" type="checkbox"> Show archived</label>
    </template>

    <LoadState :of="answer" failed="The graph could not be loaded." :is-empty="() => !graph.nodes.length">
      <div class="mission">
        <div class="card mission__graph">
          <GraphCanvas :graph="shown" :selected="selected" :ready="ready" @select="selected = $event" @open="openById">
            <p v-if="!shown.nodes.length" class="mission__note mission__note--none">
              <template v-if="words.trim()">Nothing that is shown has “{{ words.trim() }}” in its name. <button type="button" class="btn sm ghost" @click="words = ''">Clear</button></template>
              <template v-else>Every state is hidden.</template>
            </p>
            <p v-if="hiddenNodes.length" class="mission__note">
              {{ hiddenNodes.reduce((n, s) => n + s.nodes, 0) }} hidden: {{ hiddenNodes.map((s) => s.label.toLowerCase()).join(', ') }}.
              <button type="button" class="mission__all" @click="showAllStates">Show all</button>
            </p>
          </GraphCanvas>
        </div>
        <aside class="mission__side" aria-label="Details">
          <NodeDetails
            v-if="selectedNode" :key="selectedNode.id" :node="selectedNode" :graph="graph" :spec="specOf(selectedNode)" @select="selected = $event"
            @open="open(selectedNode)" @plan="plan(selectedNode.ref, specOf(selectedNode)?.workspace)" @discuss="discuss(selectedNode.ref, specOf(selectedNode)?.workspace)" @changed="answer.reload()"
          />
          <p v-else class="mission__hint">Select a spec or a task to see what it depends on and what can be done with it.</p>
          <StateFilter :states="states" :hidden="hidden" @toggle="toggle" />
          <NodeList v-if="critical.length" title="Critical path" about="The longest chain in which each has to wait for the one before." :items="critical" :selected="selected" @select="selected = $event" />
          <NodeList v-if="next.length" title="Next steps" about="What waits for you, tasks first." :items="next" :selected="selected" @select="selected = $event" />
        </aside>
      </div>
      <template #empty>
        <p class="mission__hint">There are no specs and no tasks yet. Write a spec in Plan, or add a task on the Board.</p>
      </template>
    </LoadState>

    <SpecDialog v-if="openSpec" :spec="openSpec" @close="openSpec = null" @plan="plan(openSpec.path, openSpec.workspace)" @discuss="discuss(openSpec.path, openSpec.workspace)" />
    <TaskDialog v-if="openTask" :key="openTask.id" v-model:tab="tab" :task="openTask" @close="openTaskId = null" />
  </PageFrame>
</template>

<style scoped>
.mission__search > .field {
  width: 200px;
}
.mission__option {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: var(--fs-base);
  color: var(--ink-2);
  cursor: pointer;
}
.mission__option > input {
  margin: 0;
  accent-color: var(--accent);
}
/* On a wide screen the graph and the panel fill the window and the panel scrolls. */
.mission {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 320px;
  gap: 14px;
  height: max(480px, calc(100dvh - 190px));
}
.mission__side {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  overflow-y: auto;
}
.mission__side > * {
  flex: none;
}
.mission__hint {
  margin: 0;
  font-size: var(--fs-base);
  line-height: 1.5;
  color: var(--ink-3);
}
.mission__note {
  width: fit-content;
  margin: 0 0 4px;
  padding: 1px 6px;
  border-radius: var(--r-xs);
  background: color-mix(in srgb, var(--bg-card) 85%, transparent);
  font-size: 12px;
  color: var(--ink-3);
}
.mission__note--none {
  font-size: var(--fs-base);
}
.mission__all {
  padding: 0;
  border: none;
  background: none;
  color: var(--ink-2);
  font: inherit;
  text-decoration: underline;
  text-underline-offset: 2px;
  cursor: pointer;
}
@media (max-width: 1180px) {
  .mission {
    grid-template-columns: minmax(0, 1fr);
    height: auto;
  }
  .mission__graph {
    height: clamp(340px, 56dvh, 620px);
  }
  .mission__side {
    overflow: visible;
  }
}
</style>
