<script setup lang="ts">
// The bar over the pages of a workspace, with what is at hand on all of them: the chat, the
// terminal and the shortcuts. The workspace is named at the top of the rail.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, oneThing, wayBack, type BarCommand } from '../ui/bar';
import PageBar from '../ui/PageBar.vue';
import { hint } from '../ui/shortcuts';
import { PHONE, useMedia } from '../lib/useSize';
import { useChatWindowStore } from '../chat/chatWindow';
import { useSubjectStore } from '../chat/subject';
import { useDockStore } from '../terminal/dock';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { pageAt } from './nav';
import RecordingMark from './RecordingMark.vue';

const route = useRoute();
const ui = useUiStore();
const chat = useChatWindowStore();
const subject = useSubjectStore();
const dock = useDockStore();
const workspaces = useWorkspacesStore();

const page = computed(() => pageAt(route.path));
const phone = useMedia(PHONE);
/** What a phone has no bar at its foot for, and what no list leads to. */
const alone = computed(() => phone.value && !!oneThing.value && !wayBack.value);

const canChat = computed(() => workspaces.activeId !== '' && !chat.pageHasChat);
// The bar at the foot of a phone leads to the chat.
const chatInMenu = computed(() => canChat.value && (!phone.value || !!oneThing.value || !!subject.here || chat.open));
const commands = computed<BarCommand[]>(() => [
  ...(chatInMenu.value ? [{ id: 'chat', label: subject.here ? 'Chat about this' : 'Chat', icon: 'chat', checked: chat.open || undefined, run: chat.toggle } as const] : []),
  ...(workspaces.activeId ? [{ id: 'terminal', label: 'Terminal', icon: 'terminal', checked: dock.terminalOpen || undefined, run: dock.toggleTerminal } as const] : []),
]);
</script>

<template>
  <!-- Below a page the name is the way back to it. -->
  <PageBar :name="page?.label" :to="page && page.to !== route.path ? page.to : undefined" :commands="commands">
    <template #before>
      <button v-if="alone" type="button" class="icon-btn" title="Navigation" aria-label="Navigation" :aria-expanded="ui.railOpen" @click="ui.railOpen = true"><AppIcon name="menu" /></button>
    </template>
    <RecordingMark />
    <template v-if="!barIsTight">
      <button
        v-if="canChat" type="button" class="icon-btn" :class="{ on: chat.open }" :aria-pressed="chat.open"
        aria-label="Chat" :title="`Chat (${hint('chat')})`" @click="chat.toggle()"
      ><AppIcon name="chat" /></button>
      <button
        v-if="workspaces.activeId" type="button" class="icon-btn" :class="{ on: dock.terminalOpen }" :aria-pressed="dock.terminalOpen"
        aria-label="Terminal" :title="`Terminal (${hint('terminal')})`" @click="dock.toggleTerminal()"
      ><AppIcon name="terminal" /></button>
      <button
        v-if="!phone" type="button" class="icon-btn" aria-label="Keyboard shortcuts" :title="`Keyboard shortcuts (${hint('help')})`"
        @click="ui.showShortcuts = true"
      ><AppIcon name="keyboard" /></button>
    </template>
  </PageBar>
</template>
