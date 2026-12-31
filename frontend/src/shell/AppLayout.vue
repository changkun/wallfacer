<script setup lang="ts">
// The frame of the console: the rail, the top bar, the page with the panels
// docked around it, and the dialogs that every page can open.
import { computed, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import OfflineBar from '../ui/OfflineBar.vue';
import PaneEdge from '../ui/PaneEdge.vue';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import EnlargedDiagram from '../ui/diagram/EnlargedDiagram.vue';
import Toaster from '../ui/Toaster.vue';
import { useOneThing } from '../ui/bar';
import { useShortcuts } from '../ui/shortcuts';
import { BOARD, FILES, PLAN } from '../lib/links';
import { getStored, setStored } from '../lib/storage';
import { PHONE, useMedia } from '../lib/useSize';
import ChatWindow from '../chat/ChatWindow.vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { useLastProject } from '../projects/here';
import ProjectDialog from '../projects/ProjectDialog.vue';
import { offerDictation } from '../recording/dictation';
import TaskDialogs from '../task/TaskDialogs.vue';
import OpenBoardDialog from '../team/OpenBoardDialog.vue';
import DockWorkspace from '../terminal/DockWorkspace.vue';
import { useDockStore } from '../terminal/dock';
import { useFileTreeStore } from '../files/fileTree';
import { useConfigStore } from '../stores/config';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import AppRail from './AppRail.vue';
import BottomBar from './BottomBar.vue';
import CommandPalette from './CommandPalette.vue';
import MoreSheet from './MoreSheet.vue';
import RecordingWarning from './RecordingWarning.vue';
import ShortcutsDialog from './ShortcutsDialog.vue';
import Topbar from './Topbar.vue';
import WhoseWorkspace from './WhoseWorkspace.vue';
import { useNewChat } from './newChat';
import { useNewTask } from './newTask';
import { useRailWidth } from './railWidth';
import { useAccount } from './useAccount';
import { usePageLoading } from './usePageLoading';
import { usePageTitle } from './usePageTitle';
import { useLiveTasks } from './useLiveTasks';
import { useNotices } from './useNotices';
import { useWorkspaceAddress } from './useWorkspaceAddress';
import { useWorkspaceGate } from './useWorkspaceGate';

const FOLDED_KEY = 'wallfacer-sidebar-collapsed';

const router = useRouter();
const config = useConfigStore();
const workspaces = useWorkspacesStore();
const ui = useUiStore();
const chat = useChatWindowStore();
const dock = useDockStore();

const phone = useMedia(PHONE);
const folded = ref(getStored(FOLDED_KEY) === '1');
watch(folded, (on) => setStored(FOLDED_KEY, on ? '1' : '0'));
const rail = useRailWidth();

useLiveTasks();
useNotices();
useAccount();
offerDictation();
const ready = useWorkspaceAddress();
/** No workspace is open, and none will be by itself. */
const none = computed(() => ready.value && !workspaces.activeId);
const pageNeedsOne = useWorkspaceGate();
/** The first page is in the place of the one that the address names. */
const first = computed(() => ready.value && pageNeedsOne.value);
usePageTitle(first);
usePageLoading();
useLastProject();

onMounted(() => {
  if (!config.server) void config.load();
  void workspaces.list();
});
// The one opened last comes first in the list, and a new one is not in it yet.
watch(() => workspaces.activeId, (id, before) => {
  if (id && (before || !workspaces.workspaces.some((w) => w.id === id))) void workspaces.list();
});

// A person writes in the terminal, and a panel at the foot has no room for the bar of a phone.
// Without a workspace all of the bar would lead to the first page.
useOneThing(() => dock.terminalOpen || none.value);

// Once opened, the window stays: an answer goes on while it is out of sight.
const chatShown = computed(() => workspaces.activeId !== '' && chat.open && !chat.pageHasChat);
const chatStarted = ref(false);
watch(chatShown, (on) => { if (on) chatStarted.value = true; }, { immediate: true });

const newChat = useNewChat();
useShortcuts({
  palette: () => { ui.showPalette = true; },
  newChat: () => { if (workspaces.activeId) void newChat(); },
  newTask: useNewTask(),
  terminal: () => { if (workspaces.activeId) dock.toggleTerminal(); },
  files: () => {
    if (workspaces.activeId) useFileTreeStore().wanted = true;
    void router.push(FILES);
  },
  plan: () => { void router.push(router.currentRoute.value.path === PLAN ? BOARD : PLAN); },
  chat: () => { if (workspaces.activeId && !chat.pageHasChat) chat.toggle(); },
  settings: () => { void router.push('/settings'); },
  help: () => { ui.showShortcuts = true; },
});
</script>

<template>
  <div class="app-shell" :style="rail.style.value">
    <AppRail v-if="!phone" :class="{ 'app-rail--pulled': rail.edge.pulled.value }" :collapsed="folded" :no-workspace="none" @toggle="folded = !folded" />
    <PaneEdge v-if="!phone && !folded" :edge="rail.edge" label="Sidebar width" />
    <div class="app-main" :aria-busy="ui.switchingWorkspace || !ready || undefined">
      <Topbar v-if="phone || !first" :unnamed="first" :leads-back="phone || folded" />
      <OfflineBar />
      <RecordingWarning />
      <DockWorkspace><slot v-if="ready" /></DockWorkspace>
      <BottomBar v-if="phone" />
      <div v-if="ui.switchingWorkspace" class="app-switching" role="status">
        <AppIcon name="spinner" :size="24" /> Opening the workspace…
      </div>
    </div>

    <ChatWindow v-if="chatStarted" v-show="chatShown" />
    <CommandPalette v-if="ui.showPalette" />
    <MoreSheet v-if="phone" />
    <WhoseWorkspace />
    <ProjectDialog />
    <OpenBoardDialog />
    <ShortcutsDialog />
    <TaskDialogs />
    <EnlargedDiagram />
    <ConfirmDialog />
    <Toaster />
  </div>
</template>

<style scoped>
/* The page is a sheet with round corners that lies on the ground of the rail, with a little of
   that ground around it. A phone has no room for that. */
.app-shell {
  display: flex;
  height: 100dvh;
  /* The rail lies on it with a theme of its own, in which --bg-deep is another color. */
  --ground: var(--bg-deep);
  background: var(--ground);
  color: var(--ink);
  font-family: var(--font-sans);
  font-size: var(--fs-base);
}
.app-main {
  position: relative;
  display: flex;
  flex-direction: column;
  flex: 1;
  min-width: 0;
  margin: 8px 8px 8px 0;
  border-radius: var(--r-xl);
  background: var(--bg);
  box-shadow: 0 0 0 1px var(--rule);
  /* The page scrolls inside its own column. What reaches out of it,
     such as the blur of a bar, is no reason to move it. */
  overflow: clip;
}
/* Over the page, which still shows the workspace that is being left. */
.app-switching {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 12px;
  background: color-mix(in srgb, var(--bg) 80%, transparent);
  font-weight: var(--fw-medium);
}
@media (max-width: 860px) {
  .app-main {
    z-index: 0;
    margin: 0;
    border-radius: 0;
    box-shadow: none;
  }
}
</style>
