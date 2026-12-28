<script setup lang="ts">
// The bar over every page: where the person is, the page's own controls, and
// what is at hand everywhere: the chat, the terminal and the shortcuts.
import { computed } from 'vue';
import { RouterLink, useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { hint } from '../ui/shortcuts';
import { useChatWindowStore } from '../chat/chatWindow';
import ProjectMenu from '../projects/ProjectMenu.vue';
import { useProjectsStore } from '../projects/projects';
import { useDockStore } from '../terminal/dock';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { pageOf, showsProjects } from './nav';

const route = useRoute();
const ui = useUiStore();
const chat = useChatWindowStore();
const dock = useDockStore();
const workspaces = useWorkspacesStore();
const projects = useProjectsStore();

const page = computed(() => pageOf(route));
</script>

<template>
  <header class="topbar frost">
    <button
      type="button" class="icon-btn topbar-menu" title="Open the navigation" aria-label="Open the navigation"
      :aria-expanded="ui.railOpen" @click="ui.railOpen = true"
    ><AppIcon name="menu" /></button>
    <nav class="crumb" aria-label="You are here">
      <span v-if="workspaces.activeName" :class="{ leaf: !page }">{{ workspaces.activeName }}</span>
      <template v-if="projects.several && showsProjects(route.path)">
        <span class="sep" aria-hidden="true">›</span>
        <span class="crumb__project"><ProjectMenu /></span>
      </template>
      <template v-if="page">
        <span v-if="workspaces.activeName" class="sep" aria-hidden="true">›</span>
        <!-- Below the page there is a way back to it. -->
        <RouterLink v-if="!page.to.startsWith(route.path)" class="leaf" :to="page.to">{{ page.label }}</RouterLink>
        <span v-else class="leaf">{{ page.label }}</span>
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
