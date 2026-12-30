<script setup lang="ts">
// The map of the plan: every spec and task of the workspace, in the order in which they depend on
// each other, with what the person can do next. A phone has the order as a list; a wider window
// draws it, with the list beside it. A task opens over the map, which stays as it is below.
import { computed, ref, shallowRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import { useChatWindowStore } from '../../chat/chatWindow';
import { t } from '../../i18n';
import { taskOnMap } from '../../lib/links';
import { PHONE, useMedia } from '../../lib/useSize';
import ProjectInBar from '../../projects/ProjectInBar.vue';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useSpecStore, type Spec } from '../../stores/specs';
import OpenTask from '../../task/open/OpenTask.vue';
import { useIsBelow } from '../../task/open/place';
import { panelRoom } from '../../ui/asidePane';
import { useDialogStore } from '../../ui/dialog';
import EmptyPage from '../../ui/EmptyPage.vue';
import LoadState from '../../ui/LoadState.vue';
import { useSpecLink } from '../useSpecLink';
import { narrowed, type Node, type Part } from './graph';
import GraphCanvas from './GraphCanvas.vue';
import NodeDetails from './NodeDetails.vue';
import { keepParts, shownParts } from './parts';
import PartsFilter from './PartsFilter.vue';
import SpecDialog from './SpecDialog.vue';
import { useGraph } from './useGraph';
import WorkChain from './WorkChain.vue';

/** Whether what is over is there from the archive too. */
const archived = defineModel<boolean>('archived', { required: true });
/** Only what has them in its name is shown. */
const words = defineModel<string>('words', { required: true });

const workspace = useOpenWorkspaceStore();
const specs = useSpecStore();
const chat = useChatWindowStore();
const dialog = useDialogStore();
const router = useRouter();
const specLink = useSpecLink();
const phone = useMedia(PHONE);
/** The details are below the graph, and not at its right. */
const stacked = useMedia('(max-width: 1180px)');

const parts = ref(shownParts());
function choose(next: ReadonlySet<Part>) {
  parts.value = next;
  keepParts(next);
}
const { answer, graph } = useGraph(computed(() => archived.value && parts.value.has('done')));
const shown = computed(() => narrowed(graph.value, words.value, parts.value));

const selected = ref<string | null>(null);
const selectedNode = computed(() => graph.value.nodes.find((n) => n.id === selected.value) ?? null);
// The chat is about the spec that has the focus.
watch(selected, () => { if (selectedNode.value?.kind === 'spec') specs.focusSpec(selectedNode.value.ref, selectedNode.value.workspace); });

const specOf = (node: Node) => (node.kind === 'spec' ? specs.find(node.ref, node.workspace) : undefined);
const openSpec = shallowRef<Spec | null>(null);
const isBelow = useIsBelow();
async function open(node: Node) {
  if (node.kind === 'task') {
    await router.push(taskOnMap(node.ref));
    return;
  }
  openSpec.value = specOf(node) ?? null;
  if (!openSpec.value) await dialog.alert(specs.error || t('It no longer exists.'), t('The spec could not be opened'));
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
  <main class="map under-bar" :class="{ 'is-below': isBelow }" aria-label="Map of the plan" :inert="isBelow || undefined">
    <ProjectInBar v-if="!isBelow" />

    <LoadState :of="answer" failed="The map could not be loaded." :is-empty="() => !graph.nodes.length">
      <div class="map__parts">
        <div v-if="!phone" class="map__graph">
          <GraphCanvas :graph="shown" :selected="selected" @select="selected = $event" @open="openById" />
        </div>
        <component :is="phone ? 'div' : 'aside'" class="map__side" :aria-label="phone ? undefined : t('Details')" :inert="(panelRoom > 0 && !stacked) || undefined">
          <NodeDetails
            v-if="selectedNode && !phone" :key="selectedNode.id" :node="selectedNode" :graph="graph" :spec="specOf(selectedNode)" @select="selected = $event"
            @open="open(selectedNode)" @changed="answer.reload()"
          />
          <PartsFilter v-model:archived="archived" class="map__show" :parts="parts" :graph="graph" @update:parts="choose" />
          <p v-if="!shown.nodes.length" class="map__none">
            <template v-if="words.trim()">No matches for “{{ words.trim() }}”. <button type="button" class="btn quiet" @click="words = ''">Clear</button></template>
            <template v-else>Nothing to show</template>
          </p>
          <WorkChain v-else :graph="graph" :shown="shown" :selected="phone ? undefined : selected" @select="selected = $event" />
        </component>
      </div>
      <template #empty><EmptyPage line="No specs or tasks yet" /></template>
    </LoadState>

    <SpecDialog v-if="openSpec" :spec="openSpec" @close="openSpec = null" @plan="plan(openSpec.path, openSpec.workspace)" @discuss="discuss(openSpec)" />
  </main>
  <OpenTask />
</template>

<style scoped>
.map {
  flex: 1;
  display: flex;
  flex-direction: column;
  box-sizing: border-box;
  min-height: 0;
  width: 100%;
  padding: calc(10px + var(--under-bar)) 10px var(--foot-room);
}
/* On a wide screen the graph and the panel fill the window and the panel scrolls. */
.map__parts {
  flex: 1;
  display: grid;
  grid-template-columns: minmax(0, 1fr) 340px;
  gap: 10px;
  min-height: 0;
}
.map__side {
  display: flex;
  flex-direction: column;
  gap: 16px;
  min-width: 0;
  padding-bottom: 10px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.map__side > * {
  flex: none;
}
.map__show {
  padding: 0 10px;
}
.map__none {
  margin: 0;
  padding: 0 10px;
  color: var(--ink-3);
}
/* An open task lies over it. */
.map__side[inert] {
  visibility: hidden;
}
@media (max-width: 1180px) {
  .map {
    overflow-y: auto;
    overscroll-behavior-y: contain;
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
