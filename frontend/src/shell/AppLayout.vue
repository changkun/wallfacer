<script setup lang="ts">
// The frame of the console: the rail, the top bar, the page with the panels
// docked around it, and the dialogs that every page can open.
import { computed, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import { useShortcuts } from '../ui/shortcuts';
import { BOARD } from '../lib/links';
import { useConnection } from '../lib/connection';
import { getStored, setStored } from '../lib/storage';
import ChatWindow from '../chat/ChatWindow.vue';
import { useChatWindowStore } from '../chat/chatWindow';
import { offerDictation } from '../recording/dictation';
import SystemPromptsManager from '../settings/SystemPromptsManager.vue';
import TaskDialogs from '../task/TaskDialogs.vue';
import DockWorkspace from '../terminal/DockWorkspace.vue';
import { useDockStore } from '../terminal/dock';
import { useConfigStore } from '../stores/config';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import AppRail from './AppRail.vue';
import CommandPalette from './CommandPalette.vue';
import RecordingLine from './RecordingLine.vue';
import ShortcutsDialog from './ShortcutsDialog.vue';
import Topbar from './Topbar.vue';
import WorkspaceDialog from './WorkspaceDialog.vue';
import { usePageLoading } from './usePageLoading';
import { usePageTitle } from './usePageTitle';
import { useLiveTasks } from './useLiveTasks';
import { useNotices } from './useNotices';
import { useWorkspaceAddress } from './useWorkspaceAddress';

const FOLDED_KEY = 'wallfacer-sidebar-collapsed';

const router = useRouter();
const config = useConfigStore();
const workspaces = useWorkspacesStore();
const ui = useUiStore();
const chat = useChatWindowStore();
const dock = useDockStore();

const folded = ref(getStored(FOLDED_KEY) === '1');
watch(folded, (on) => setStored(FOLDED_KEY, on ? '1' : '0'));

useLiveTasks();
useNotices();
offerDictation();
const connection = useConnection();
const ready = useWorkspaceAddress();
usePageTitle();
usePageLoading();

onMounted(() => {
  if (!config.server) void config.load();
  void workspaces.list();
});

// Once opened, the window stays: an answer goes on while it is out of sight.
const chatShown = computed(() => workspaces.activeId !== '' && chat.open && !chat.pageHasChat);
const chatStarted = ref(false);
watch(chatShown, (on) => { if (on) chatStarted.value = true; }, { immediate: true });

const onBoard = () => router.currentRoute.value.path === BOARD;
useShortcuts({
  palette: () => { ui.showPalette = true; },
  newTask: () => { ui.newTask = true; void router.push(BOARD); },
  terminal: () => { if (workspaces.activeId) dock.toggleTerminal(); },
  explorer: () => {
    ui.showExplorer = !(onBoard() && ui.showExplorer);
    if (!onBoard()) void router.push(BOARD);
  },
  plan: () => { void router.push(router.currentRoute.value.path === '/plan' ? BOARD : '/plan'); },
  chat: () => { if (workspaces.activeId && !chat.pageHasChat) chat.toggle(); },
  settings: () => { void router.push('/settings'); },
  help: () => { ui.showShortcuts = true; },
});
</script>

<template>
  <div class="app-shell">
    <AppRail :collapsed="folded" @toggle="folded = !folded" />
    <div v-if="ui.railOpen" class="rail-scrim" aria-hidden="true" @click="ui.railOpen = false" />
    <div class="app-main">
      <Topbar />
      <p v-if="connection.offline" class="app-offline frost" role="status">
        <AppIcon name="warning" /> No connection to Wallfacer. What you see may be out of date. Trying again…
      </p>
      <RecordingLine />
      <DockWorkspace><slot v-if="ready" /></DockWorkspace>
      <div v-if="ui.switchingWorkspace" class="app-switching" role="status">
        <AppIcon name="spinner" :size="24" /> Opening the workspace…
      </div>
    </div>

    <ChatWindow v-if="chatStarted" v-show="chatShown" />
    <CommandPalette v-if="ui.showPalette" />
    <WorkspaceDialog />
    <SystemPromptsManager v-model="ui.showSystemPrompts" />
    <ShortcutsDialog />
    <TaskDialogs />
    <ConfirmDialog />
    <Toaster />
  </div>
</template>

<style scoped>
/* The rail is the desk and the content is paper on it: the shell paints the
   deep ground, the rail sits on it with no border, and .app-main is a card
   inset by 8px. */
.app-shell {
  display: flex;
  height: 100dvh;
  background: var(--bg-deep);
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
  background: var(--bg);
  border: 1px solid var(--rule);
  border-radius: var(--r-xl);
  /* The card clips its corners; the page scrolls inside its own column. */
  overflow: hidden;
}
.rail-scrim {
  display: none;
}
.app-offline {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  position: relative;
  padding: 6px 16px 6px 20px;
  --frost-on: color-mix(in srgb, var(--warn) 16%, var(--bg));
  border-bottom: 1px solid var(--rule);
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
    border: 0;
    border-radius: 0;
  }
  .rail-scrim {
    display: block;
    position: fixed;
    inset: 0;
    z-index: 9;
    background: var(--glass-dim);
    animation: fade var(--dur-in) var(--ease-fluid);
  }
}
</style>
