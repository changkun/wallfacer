<script setup lang="ts">
// The bar over the pages of a workspace, with what is at hand on all of them: the chat
// and the terminal. The workspace is named at the top of the rail.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, oneThing, wayBack, type BarCommand } from '../ui/bar';
import PageBar from '../ui/PageBar.vue';
import { hint } from '../ui/shortcuts';
import { agentsIn, projectOf } from '../lib/links';
import { NARROW, PHONE, useMedia } from '../lib/useSize';
import { useChatWindowStore } from '../chat/chatWindow';
import { useSubjectStore } from '../chat/subject';
import { useDockStore } from '../terminal/dock';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import LibraryTabs from './LibraryTabs.vue';
import { useLibrary } from './library';
import { pageAt, pageOf, PHONE_PAGES } from './nav';
import RecordingMark from './RecordingMark.vue';

defineProps<{ /** The page is not the one that the address names. */ unnamed?: boolean }>();
const route = useRoute();
const ui = useUiStore();
const chat = useChatWindowStore();
const subject = useSubjectStore();
const dock = useDockStore();
const workspaces = useWorkspacesStore();

const narrow = useMedia(NARROW);
const page = computed(() => {
  // The page of a project says itself which one it is.
  if (projectOf(route.path) !== undefined) return undefined;
  // One agent is below all of them, and the list of the settings is not beside it.
  return narrow.value && agentsIn(route.query).what ? pageOf(route) : pageAt(route.path);
});
const library = useLibrary();
const phone = useMedia(PHONE);
/** One of the pages at the foot of a phone, where nothing leads back. */
const first = computed(() => phone.value && PHONE_PAGES.some((p) => p.to === route.path));
/** What a phone has no bar at its foot for, and what no list leads to. */
const alone = computed(() => phone.value && !!oneThing.value && !wayBack.value);

const canChat = computed(() => workspaces.activeId !== '' && !chat.pageHasChat);
const commands = computed<BarCommand[]>(() => [
  ...(canChat.value ? [{ id: 'chat', label: subject.here ? 'Chat about this' : 'Chat', icon: 'chat-window', checked: chat.open || undefined, run: chat.toggle } as const] : []),
  ...(workspaces.activeId ? [{ id: 'terminal', label: 'Terminal', icon: 'terminal', checked: dock.terminalOpen || undefined, run: dock.toggleTerminal } as const] : []),
]);
</script>

<template>
  <!-- Below a page the name is the way back to it. -->
  <PageBar :name="unnamed ? undefined : page?.label" :large="first" :to="page && page.to !== route.path ? page.to : undefined" :commands="commands">
    <template #before>
      <button v-if="alone" type="button" class="icon-btn" title="Navigation" aria-label="Navigation" aria-haspopup="dialog" :aria-expanded="ui.showMore" @click="ui.showMore = true"><AppIcon name="menu" /></button>
    </template>
    <!-- On a phone an open note or drawing has the way back instead. -->
    <template v-if="library.open.value && !unnamed && !(phone && oneThing)" #name><LibraryTabs :open="library.open.value" /></template>
    <RecordingMark />
    <template v-if="!barIsTight">
      <button
        v-if="canChat" type="button" class="icon-btn" :class="{ on: chat.open }" :aria-pressed="chat.open"
        aria-label="Chat" :title="`Chat (${hint('chat')})`" @click="chat.toggle()"
      ><AppIcon name="chat-window" /></button>
      <button
        v-if="workspaces.activeId" type="button" class="icon-btn" :class="{ on: dock.terminalOpen }" :aria-pressed="dock.terminalOpen"
        aria-label="Terminal" :title="`Terminal (${hint('terminal')})`" @click="dock.toggleTerminal()"
      ><AppIcon name="terminal" /></button>
    </template>
  </PageBar>
</template>
