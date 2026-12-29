<script setup lang="ts">
// The files of the workspace: the list at the side, and beside it what is open, with one tab
// each in the bar. The address names the file on top and the line to go to, so that any screen can lead
// to a place in the code.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useSubject } from '../chat/subject';
import { useFileComments } from '../comments/fileComments';
import { isPath, within } from '../lib/paths';
import { FILES } from '../lib/links';
import { NARROW, useMedia } from '../lib/useSize';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import { useOneThing } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import PaneEdge from '../ui/PaneEdge.vue';
import PaneRail from '../ui/PaneRail.vue';
import { usePaneWidth } from '../ui/paneWidth';
import { useWhileSeen } from '../ui/whileSeen';
import { useEditorTabsStore } from './editorTabs';
import EditorTabStrip from './EditorTabStrip.vue';
import FileEditor from './FileEditor.vue';
import FilesList from './FilesList.vue';
import { useFileTreeStore } from './fileTree';
import { usePagesStore } from './pages';

const route = useRoute();
const router = useRouter();
const workspace = useOpenWorkspaceStore();
const tabs = useEditorTabsStore();
const tree = useFileTreeStore();
const pane = usePaneWidth({ width: 'wallfacer-explorer-width', folded: 'wallfacer-explorer-folded' });
useFileComments();

const PAGES_EVERY_MS = 5000;
const { list: pages } = usePagesStore();
onMounted(() => { if (!pages.loading.value) void pages.reload(); });
useWhileSeen(pages.reload, PAGES_EVERY_MS);

const asked = computed(() => (typeof route.query.file === 'string' ? route.query.file : ''));
// An agent names a file from the first folder on, which is where it works.
const named = computed(() => (asked.value ? within(asked.value, isPath(asked.value) ? workspace.openable : workspace.folders.slice(0, 1)) : null));
/** A narrow window has room for one of them: the list, or what is open. */
const narrow = useMedia(NARROW);
const listing = ref(!asked.value);
const opened = computed(() => !(narrow.value && listing.value));
useOneThing(() => (listing.value ? undefined : { label: 'All files', to: FILES }));

tabs.restore();
watch(() => route.query, () => {
  // Asked for without a file, the page leads back to the list.
  if (!asked.value) {
    listing.value = true;
    follow();
  }
  if (!named.value) return;
  const line = Number(route.query.line) || undefined;
  listing.value = false;
  if (named.value.path === tabs.activeId && !line) return;
  tabs.openFile(named.value.folder, named.value.path, { line });
}, { immediate: true });

/**
 * The address names the file on top, also after another workspace was opened. In a narrow
 * window it names none while the list is there, which the way back leads to.
 */
function follow() {
  if (!opened.value) return;
  const path = tabs.activeId;
  if ((named.value?.path ?? asked.value) === path) return;
  const { file: _file, line: _line, ...others } = route.query;
  void router[narrow.value && !asked.value ? 'push' : 'replace']({ query: path ? { ...others, file: path } : others });
}
watch([() => tabs.activeId, () => workspace.id, opened], follow);
watch(() => tabs.find(tabs.activeId), (tab) => { if (tab && workspace.folders.includes(tab.workspace)) tree.reveal(tab.workspace, tab.path); }, { immediate: true });

/** The name is asked for in the list, which may be hidden. */
function makeFile() {
  pane.fold(false);
  tree.begin('file');
}

useSubject(() => {
  const tab = opened.value ? tabs.find(tabs.activeId) : undefined;
  if (!tab) return null;
  const text = `@${tree.placeOf(tab.workspace, tab.path)}`;
  return { kind: 'file', id: tab.path, name: tabs.labelFor(tab), give: async () => ({ text }) };
});
</script>

<template>
  <InBar v-if="opened" place="beside">
    <EditorTabStrip />
  </InBar>
  <InBar v-if="workspace.folders.length && !(narrow && opened)" place="tools">
    <button type="button" class="btn quiet" aria-label="New file" @click="makeFile"><AppIcon name="add" :size="14" /> <span class="topbar__word">New file</span></button>
  </InBar>
  <div class="files under-bar" :class="{ 'files--listing': listing }">
    <FilesList v-show="!pane.folded.value" class="files__list" :style="{ '--list-width': `${pane.width.value}px` }" @chosen="listing = false" @fold="pane.fold(true)" />
    <PaneEdge v-show="!pane.folded.value" class="files__edge" :edge="pane.edge" />
    <PaneRail class="files__rail" :pane="pane" />
    <main class="files__open">
      <FileEditor v-for="tab in tabs.tabs" v-show="tabs.activeId === tab.path" :key="tab.path" :path="tab.path" :on-top="opened && tabs.activeId === tab.path" />
      <p v-if="asked && !named" class="files__none" role="alert">{{ asked }} is not in this workspace.</p>
      <p v-else-if="!tabs.tabs.length" class="files__none">No file open.</p>
    </main>
  </div>
</template>

<style scoped>
.files {
  display: flex;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.files__list {
  flex: none;
  width: var(--list-width);
  border-right: 1px solid var(--rule);
}
.files__open {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding-top: var(--under-bar);
}
.files__none {
  margin: auto;
  padding: 24px;
  color: var(--ink-3);
  text-align: center;
}
@media (max-width: 900px) {
  .files__edge,
  .files .files__rail,
  .files:not(.files--listing) .files__list,
  .files--listing .files__open {
    display: none;
  }
  .files--listing .files__list {
    display: flex !important;
    width: 100%;
    border-right: none;
    background: var(--bg); /* it is the page, and no list beside one */
  }
}
</style>
