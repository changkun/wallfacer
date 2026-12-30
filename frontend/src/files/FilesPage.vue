<script setup lang="ts">
// The files of the workspace. The address names what is open: a file, with one tab for each in
// the bar, a folder where there is no room for the tree, or nothing, which is the page to begin
// at. It names a line of the file too, so that any screen can lead to a place in the code.
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useSubject } from '../chat/subject';
import { useFileComments } from '../comments/fileComments';
import { t } from '../i18n';
import { FILES, folderLink } from '../lib/links';
import { isPath, parentOf, within } from '../lib/paths';
import { NARROW, useMedia } from '../lib/useSize';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useOneThing, type WayBack } from '../ui/bar';
import BarSearch from '../ui/BarSearch.vue';
import InBar from '../ui/InBar.vue';
import PaneEdge from '../ui/PaneEdge.vue';
import PaneRail from '../ui/PaneRail.vue';
import { usePaneWidth } from '../ui/paneWidth';
import SearchField from '../ui/SearchField.vue';
import { vSideList } from '../ui/sideList';
import { useShortcuts } from '../ui/shortcuts';
import { useWhileSeen } from '../ui/whileSeen';
import { useEditorTabsStore } from './editorTabs';
import EditorTabStrip from './EditorTabStrip.vue';
import type { Made } from './entries';
import FileEditor from './FileEditor.vue';
import FilesList from './FilesList.vue';
import FilesStart from './FilesStart.vue';
import { entryAt, useFileTreeStore, type Entry } from './fileTree';
import { useFolderChanges } from './folderChanges';
import FolderPage from './FolderPage.vue';
import FoundFiles from './FoundFiles.vue';
import NewMenu from './NewMenu.vue';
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

// With nothing to save too, where the browser would offer to save the page.
useShortcuts({ save: () => { void tabs.save(tabs.activeId); } });
useFolderChanges(() => tabs.tabs.map((t) => parentOf(t.path)), tabs.lookAgain);

const inAddress = (name: string) => (typeof route.query[name] === 'string' ? route.query[name] : '');
const asked = computed(() => inAddress('file'));
// An agent names a file from the first folder on, which is where it works.
const named = computed(() => (asked.value ? within(asked.value, isPath(asked.value) ? workspace.openable : workspace.folders.slice(0, 1)) : null));
/** The folder that the address names, or null for one that is not in the workspace. */
const folder = computed<Entry | null>(() => {
  const path = inAddress('folder');
  if (!path) return null;
  const root = tree.roots.find((r) => r.path === path);
  const at = root ? null : within(path, workspace.folders);
  return root ?? (at && entryAt(at.folder, at.path, true));
});

/** A narrow window has no room for the tree beside the file, and shows one of them at a time. */
const narrow = useMedia(NARROW);
/** The place in the list that the open file was found at, or null when a link has led to it. */
const foundAt = ref<string | null>(null);

tabs.restore();
watch(() => route.query, () => {
  if (!asked.value) {
    foundAt.value = folder.value?.path ?? '';
    if (folder.value && !narrow.value) showInTree(folder.value);
  }
  if (!named.value) {
    tabs.activeId = '';
    return;
  }
  const line = Number(route.query.line) || undefined;
  if (named.value.path === tabs.activeId && !line) return;
  tabs.openFile(named.value.folder, named.value.path, { line });
}, { immediate: true });

/** The address names the file on top, also after another workspace was opened. */
function follow() {
  const path = tabs.activeId;
  if ((named.value?.path ?? asked.value) === path) return;
  if (!path && narrow.value && named.value) {
    void router.replace(back.value?.to ?? FILES); // deleted or closed, and there is no other tab to see
    return;
  }
  const { file: _file, line: _line, folder: _folder, ...others } = route.query;
  void router[asked.value ? 'replace' : 'push']({ query: path ? { ...others, file: path } : others });
}
watch(() => workspace.id, follow);
// Without one on top the address may name a file that is not here, which the page says.
watch(() => tabs.activeId, (path) => { if (path || named.value) follow(); });
watch(() => tabs.find(tabs.activeId), (tab) => { if (tab && workspace.folders.includes(tab.workspace)) tree.reveal(tab.workspace, tab.path); }, { immediate: true });

function showInTree(it: Entry) {
  pane.fold(false);
  tree.reveal(it.root, `${it.path}/`);
  tree.at = it.id;
}

// --- One thing at a time ---

const START: WayBack = { label: t('All files'), to: FILES };
/** The page of a folder. The only folder of the workspace is on the page to begin at. */
function pageOf(path: string): WayBack {
  if (!path) return START;
  const isOnly = tree.roots.length === 1 && path === tree.roots[0].path;
  const root = tree.roots.find((r) => r.path === path);
  return isOnly || (!root && !within(path, workspace.folders)) ? START : { label: root?.name ?? entryAt('', path, true).name, to: folderLink(path) };
}
const back = computed<WayBack | undefined>(() => {
  if (asked.value) return pageOf(foundAt.value ?? parentOf(named.value?.path ?? ''));
  if (!folder.value) return undefined;
  return folder.value.path === folder.value.root ? START : pageOf(parentOf(folder.value.path));
});
useOneThing(() => back.value);
const words = ref('');
const found = ref<InstanceType<typeof FoundFiles> | null>(null);

// --- Something new ---

/** Where a new file goes in a narrow window: into the folder that it shows. */
const into = computed(() => folder.value ?? (tree.roots.length === 1 ? tree.roots[0] : undefined));
function make(what: Made) {
  if (narrow.value) {
    words.value = '';
    tree.begin(what, into.value);
    return;
  }
  // The name is asked for in the list, which may be hidden.
  pane.fold(false);
  tree.begin(what);
}

useSubject(() => {
  const tab = tabs.find(tabs.activeId);
  if (!tab) return null;
  const text = `@${tree.placeOf(tab.workspace, tab.path)}`;
  return { kind: 'file', id: tab.path, name: tabs.labelFor(tab), give: async () => ({ text }) };
});
</script>

<template>
  <InBar v-if="!narrow" place="beside"><EditorTabStrip /></InBar>
  <InBar v-if="workspace.folders.length && !(narrow && asked)" place="tools">
    <BarSearch v-if="narrow" label="Find a file" :text="words" @clear="words = ''"><SearchField v-model="words" label="Find a file" @enter="found?.chooseFirst()" /></BarSearch>
    <NewMenu :files="!narrow || !!into" @make="make" />
  </InBar>
  <div class="files under-bar">
    <template v-if="!narrow">
      <FilesList v-show="!pane.folded.value" v-side-list class="files__list side-list" :style="{ '--list-width': `${pane.width.value}px` }" @fold="pane.fold(true)" />
      <PaneEdge v-show="!pane.folded.value" :edge="pane.edge" />
      <PaneRail :pane="pane" />
    </template>
    <main class="files__open">
      <FileEditor v-for="tab in tabs.tabs" v-show="tabs.activeId === tab.path" :key="tab.path" :path="tab.path" :on-top="tabs.activeId === tab.path" :alone="narrow" />
      <p v-if="asked && !named" class="files__none" role="alert">{{ asked }} is not in this workspace.</p>
      <template v-else-if="!tabs.activeId">
        <FoundFiles v-if="narrow && words.trim()" ref="found" class="files__found" :words="words.trim()" @choose="tabs.openFile" />
        <FolderPage v-else-if="narrow && folder" :key="folder.id" :of="folder" @renamed="router.replace(folderLink($event))" @gone="router.replace(back?.to ?? FILES)" />
        <FilesStart v-else :folders="narrow" />
      </template>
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
  width: var(--list-width);
}
.files__open {
  flex: 1;
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
  padding-top: var(--under-bar);
}
.files__found {
  flex: 1;
  min-height: 0;
  padding-bottom: var(--foot-room);
  overflow-y: auto;
}
.files__none {
  margin: auto;
  padding: 24px;
  color: var(--ink-3);
  text-align: center;
}
</style>
