<script setup lang="ts">
// The bar over the pages of a workspace, with what is at hand on all of them: the chat, the
// terminal and the shortcuts. The workspace is named at the top of the rail.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import PageBar from '../ui/PageBar.vue';
import { hint } from '../ui/shortcuts';
import { useChatWindowStore } from '../chat/chatWindow';
import { useDockStore } from '../terminal/dock';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { pageAt } from './nav';
import RecordingMark from './RecordingMark.vue';

const route = useRoute();
const ui = useUiStore();
const chat = useChatWindowStore();
const dock = useDockStore();
const workspaces = useWorkspacesStore();

const page = computed(() => pageAt(route.path));
</script>

<template>
  <!-- Below a page the name is the way back to it. -->
  <PageBar :name="page?.label" :to="page && page.to !== route.path ? page.to : undefined">
    <template #before>
      <button
        type="button" class="icon-btn topbar__menu" title="Open the navigation" aria-label="Open the navigation"
        :aria-expanded="ui.railOpen" @click="ui.railOpen = true"
      ><AppIcon name="menu" /></button>
    </template>
    <RecordingMark />
    <button
      v-if="workspaces.activeId && !chat.pageHasChat" type="button" class="icon-btn" :class="{ on: chat.open }" :aria-pressed="chat.open"
      aria-label="Chat" :title="`Chat (${hint('chat')})`" @click="chat.toggle()"
    ><AppIcon name="chat" /></button>
    <button
      v-if="workspaces.activeId" type="button" class="icon-btn" :class="{ on: dock.terminalOpen }" :aria-pressed="dock.terminalOpen"
      aria-label="Terminal" :title="`Terminal (${hint('terminal')})`" @click="dock.toggleTerminal()"
    ><AppIcon name="terminal" /></button>
    <button
      type="button" class="icon-btn topbar__help" aria-label="Keyboard shortcuts" :title="`Keyboard shortcuts (${hint('help')})`"
      @click="ui.showShortcuts = true"
    ><AppIcon name="keyboard" /></button>
  </PageBar>
</template>
