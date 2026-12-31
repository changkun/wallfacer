<script setup lang="ts">
// The files of the workspace. The address names what is open: a file, with one tab for each in
// the bar, a folder where there is no room for the tree, or nothing, which is the page to begin at.
import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useFileComments } from '../comments/fileComments';
import { t } from '../i18n';
import { artifactLink, FILES, folderLink } from '../lib/links';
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
import { useEditorTabsStore } from './editorTabs';
import EditorTabStrip from './EditorTabStrip.vue';
import type { Made } from './entries';
import FileEditor from './FileEditor.vue';
import { useFileOnTop } from './fileOnTop';
import FilesList from './FilesList.vue';
import FilesStart from './FilesStart.vue';
import { entryAt, useFileTreeStore, type Entry } from './fileTree';
import FolderPage from './FolderPage.vue';
import FoundFiles from './FoundFiles.vue';
import NewMenu from './NewMenu.vue';

const route = useRoute();
const router = useRouter();
const workspace = useOpenWorkspaceStore();
const tabs = useEditorTabsStore();
const tree = useFileTreeStore();
const pane = usePaneWidth({ width: 'wallfacer-explorer-width', folded: 'wallfacer-explorer-folded' });
useFileComments();

// While another page takes the place of this one, its address names nothing here.
const inAddress = (name: string) => (route.path === FILES && typeof route.query[name] === 'string' ? route.query[name] : '');
const asked = computed(() => inAddress('file'));
// An agent names a file from the first folder on, which is where it works.
const meant = computed(() => (asked.value ? within(asked.value, isPath(asked.value) ? workspace.openable : workspace.folders.slice(0, 1)) : null));
/** Chats, tasks and older links name an artifact as they name any file. It has a page of its own. */
const isArtifact = computed(() => !!meant.value && meant.value.folder === workspace.pagesFolder);
const named = computed(() => (isArtifact.value ? null : meant.value));
watch([isArtifact, meant], () => {
  if (isArtifact.value) void router.replace({ ...artifactLink(meant.value!.path), query: { ...route.query, file: meant.value!.path } });
}, { immediate: true });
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

// The composable below opens the file, which asks where it was found.
watch(() => route.query, () => {
  if (asked.value) return;
  foundAt.value = folder.value?.path ?? '';
  if (folder.value && !narrow.value) showInTree(folder.value);
}, { immediate: true });
useFileOnTop({ asked, named, left: () => (narrow.value ? back.value?.to : undefined) });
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
      <FileEditor v-for="tab in tabs.tabs" v-show="tabs.activeId === tab.path" :key="tab.path" :path="tab.path" :on-top="tabs.activeId === tab.path" :alone="narrow" :narrow="narrow" />
      <p v-if="asked && !meant" class="files__none" role="alert">{{ asked }} is not in this workspace.</p>
      <template v-else-if="!tabs.activeId && !isArtifact">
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
