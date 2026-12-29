<script setup lang="ts">
// The map of the plan: every spec and task of the workspace, in the order in which they depend
// on each other, and what the person can do next.
import { computed, ref, shallowRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import type { GraphNode } from '../../api/types';
import { useChatWindowStore } from '../../chat/chatWindow';
import { getStored, setStored } from '../../lib/storage';
import { useSpecLink } from '../useSpecLink';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useSpecStore, type Spec } from '../../stores/specs';
import { useTaskStore } from '../../stores/tasks';
import TaskDialog from '../../task/open/TaskDialog.vue';
import { reason } from '../../ui/action';
import AppMenu from '../../ui/AppMenu.vue';
import { barIsTight } from '../../ui/bar';
import { useDialogStore } from '../../ui/dialog';
import InBar from '../../ui/InBar.vue';
import LoadState from '../../ui/LoadState.vue';
import SearchField from '../../ui/SearchField.vue';
import ProjectInBar from '../../projects/ProjectInBar.vue';
import { narrowed, nextSteps, stateOf, statesIn } from './graph';
import GraphCanvas from './GraphCanvas.vue';
import NodeDetails from './NodeDetails.vue';
import NodeList from './NodeList.vue';
import SpecDialog from './SpecDialog.vue';
import StateFilter from './StateFilter.vue';
import { useGraph } from './useGraph';

const workspace = useOpenWorkspaceStore();
const tasks = useTaskStore();
const specs = useSpecStore();
const chat = useChatWindowStore();
const dialog = useDialogStore();
const router = useRouter();
const specLink = useSpecLink();

const archived = ref(false);
const { answer, graph } = useGraph(archived);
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

const next = computed(() => nextSteps(graph.value, tasks.find));
const ready = computed(() => new Set(next.value.map((n) => n.node.id)));
const critical = computed(() => graph.value.critical.flatMap((id) => {
  const node = graph.value.nodes.find((n) => n.id === id);
  return node ? [{ node, note: stateOf(node.status).label }] : [];
}));

const selected = ref<string | null>(null);
const selectedNode = computed(() => graph.value.nodes.find((n) => n.id === selected.value) ?? null);
// The chat is about the spec that has the focus.
watch(selected, () => { if (selectedNode.value?.kind === 'spec') specs.focusSpec(selectedNode.value.ref, selectedNode.value.workspace); });

const specOf = (node: GraphNode) => (node.kind === 'spec' ? specs.find(node.ref, node.workspace) : undefined);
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
function discuss({ path, workspace: folder }: Spec) {
  openSpec.value = null;
  specs.focusSpec(path, folder);
  chat.show();
}

watch(() => workspace.foldersKey, () => { selected.value = null; });
</script>

<template>
  <InBar place="tools">
    <SearchField v-model="words" class="map__search topbar__yields" label="Find by name" />
    <AppMenu v-if="barIsTight" :items="[{ id: 'archived', label: 'Show archived', checked: archived }]" label="More for the map" @select="archived = !archived" />
    <label v-else class="map__option"><input v-model="archived" type="checkbox"> Show archived</label>
  </InBar>
  <main class="map under-bar" aria-label="Map of the plan">
    <ProjectInBar />

    <LoadState :of="answer" failed="The graph could not be loaded." :is-empty="() => !graph.nodes.length">
      <div class="map__parts">
        <div class="card map__graph">
          <GraphCanvas :graph="shown" :selected="selected" :ready="ready" @select="selected = $event" @open="openById">
            <p v-if="!shown.nodes.length" class="map__note map__note--none">
              <template v-if="words.trim()">Nothing that is shown has “{{ words.trim() }}” in its name. <button type="button" class="btn quiet" @click="words = ''">Clear</button></template>
              <template v-else>Every state is hidden.</template>
            </p>
            <p v-if="hiddenNodes.length" class="map__note">
              {{ hiddenNodes.reduce((n, s) => n + s.nodes, 0) }} hidden: {{ hiddenNodes.map((s) => s.label.toLowerCase()).join(', ') }}.
              <button type="button" class="map__all" @click="showAllStates">Show all</button>
            </p>
          </GraphCanvas>
        </div>
        <aside class="map__side" aria-label="Details">
          <NodeDetails
            v-if="selectedNode" :key="selectedNode.id" :node="selectedNode" :graph="graph" :spec="specOf(selectedNode)" @select="selected = $event"
            @open="open(selectedNode)" @plan="plan(selectedNode.ref, selectedNode.workspace)" @changed="answer.reload()"
          />
          <StateFilter :states="states" :hidden="hidden" :archive="graph.nodes.some((n) => n.archived)" @toggle="toggle" />
          <NodeList v-if="critical.length" title="Critical path" about="The longest chain in which each has to wait for the one before" :items="critical" :selected="selected" @select="selected = $event" />
          <NodeList v-if="next.length" title="Next steps" about="What waits for you, tasks first" :items="next" :selected="selected" @select="selected = $event" />
        </aside>
      </div>
      <template #empty>
        <p class="map__hint">No specs and no tasks yet.</p>
      </template>
    </LoadState>

    <SpecDialog v-if="openSpec" :spec="openSpec" @close="openSpec = null" @plan="plan(openSpec.path, openSpec.workspace)" @discuss="discuss(openSpec)" />
    <TaskDialog v-if="openTask" :key="openTask.id" v-model:tab="tab" :task="openTask" @close="openTaskId = null" />
  </main>
</template>

<style scoped>
.map {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 10px;
  box-sizing: border-box;
  min-height: 0;
  width: 100%;
  padding: calc(10px + var(--under-bar)) 10px 10px;
}
.map__search {
  width: 200px;
}
.map__option {
  display: inline-flex;
  flex: none;
  align-items: center;
  gap: 6px;
  font-size: var(--fs-base);
  color: var(--ink-2);
  cursor: pointer;
}
.map__option > input {
  margin: 0;
}
/* On a wide screen the graph and the panel fill the window and the panel scrolls. */
.map__parts {
  flex: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 300px;
  gap: 10px;
  min-height: 0;
}
.map__side {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
  overflow-y: auto;
}
.map__side > * {
  flex: none;
}
.map__hint {
  margin: 0;
  font-size: var(--fs-base);
  line-height: 1.5;
  color: var(--ink-3);
}
.map__note {
  width: fit-content;
  margin: 0 0 4px;
  padding: 1px 6px;
  border-radius: var(--r-xs);
  background: color-mix(in srgb, var(--bg-card) 85%, transparent);
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.map__note--none {
  font-size: var(--fs-base);
}
.map__all {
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
  .map {
    overflow-y: auto;
  }
  .map__parts {
    flex: none;
    grid-template-columns: minmax(0, 1fr);
  }
  .map__graph {
    height: clamp(340px, 56dvh, 620px);
  }
  .map__side {
    overflow: visible;
  }
}
</style>
