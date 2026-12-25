<script setup lang="ts">
// The bar over every page: where the person is, the page's own controls, and
// what is at hand everywhere: the chat, the terminal and the shortcuts.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { hint } from '../ui/shortcuts';
import { useChatWindowStore } from '../chat/chatWindow';
import { useDockStore } from '../terminal/dock';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { pageOf } from './nav';

const route = useRoute();
const ui = useUiStore();
const chat = useChatWindowStore();
const dock = useDockStore();
const workspaces = useWorkspacesStore();

const crumb = computed(() => [workspaces.activeName, pageOf(route.path)?.label].filter(Boolean));
</script>

<template>
  <header class="topbar frost">
    <button
      type="button" class="icon-btn topbar-menu" title="Open the navigation" aria-label="Open the navigation"
      :aria-expanded="ui.railOpen" @click="ui.railOpen = true"
    ><AppIcon name="menu" /></button>
    <nav class="crumb" aria-label="You are here">
      <template v-for="(part, i) in crumb" :key="i">
        <span v-if="i > 0" class="sep" aria-hidden="true">›</span>
        <span :class="{ leaf: i === crumb.length - 1 }">{{ part }}</span>
      </template>
    </nav>
    <div class="topbar-actions">
      <div v-if="ui.topbarActions" class="topbar-page-actions">
        <component :is="ui.topbarActions" />
      </div>
      <button
        v-if="workspaces.activeId && !chat.pageHasChat" type="button" class="icon-btn" :class="{ on: chat.open }" :aria-pressed="chat.open"
        aria-label="Chat" :title="`Chat (${hint('chat')})`" @click="chat.toggle()"
      ><AppIcon name="chat" /></button>
      <button
        v-if="workspaces.activeId" type="button" class="icon-btn" :class="{ on: dock.terminalOpen }" :aria-pressed="dock.terminalOpen"
        aria-label="Terminal" :title="`Terminal (${hint('terminal')})`" @click="dock.toggleTerminal()"
      ><AppIcon name="terminal" /></button>
      <button
        type="button" class="icon-btn topbar-help" aria-label="Keyboard shortcuts" :title="`Keyboard shortcuts (${hint('help')})`"
        @click="ui.showShortcuts = true"
      ><AppIcon name="keyboard" /></button>
    </div>
  </header>
</template>
