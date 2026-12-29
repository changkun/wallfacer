<script setup lang="ts">
// The Chat page: the list of the chats beside the one that is open, whose name is in the
// bar. A narrow screen begins with what waits for the person and a new chat; the address asks
// for the open chat or for the list.
import { computed, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import { ALL_CHATS, CHAT, OPEN_CHAT } from '../lib/links';
import { NARROW, useMedia } from '../lib/useSize';
import ProjectInBar from '../projects/ProjectInBar.vue';
import AppIcon from '../ui/AppIcon.vue';
import { useOneThing } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import PaneEdge from '../ui/PaneEdge.vue';
import { usePaneWidth } from '../ui/paneWidth';
import ChatList from './ChatList.vue';
import { useChatStore } from './chats';
import ChatTitle from './ChatTitle.vue';
import { usePageChat } from './chatWindow';
import ConversationView from './ConversationView.vue';
import { isNew, NEW } from './talks';

const chats = useChatStore();
usePageChat(() => true);

const route = useRoute();
const router = useRouter();
const narrow = useMedia(NARROW);
/** Whether there is a chat to show, or will be in a moment: until the list is there, or a first message has made one. */
const hasChat = computed(() => !isNew(chats.open) || !chats.list.data.value || !!chats.known(NEW)?.sent);
/** What a narrow screen shows. */
const view = computed(() => (route.query.view === 'chat' && hasChat.value ? 'chat' : route.query.view === 'all' ? 'all' : 'start'));
useOneThing(() => (view.value === 'start' ? undefined : { label: 'Chat', to: CHAT }));

/** What the start of a narrow screen sends goes to a new chat, which is then the open one. */
function sent() {
  if (!narrow.value || view.value !== 'start') return;
  chats.choose(NEW);
  void router.push(OPEN_CHAT);
}

const pane = usePaneWidth({ width: 'wallfacer-chat-sessions-width', folded: 'wallfacer-chat-sessions-collapsed' }, 248);
const listed = computed(() => (narrow.value ? view.value === 'all' : !pane.folded.value));

function chosen() {
  if (narrow.value) void router.push(isNew(chats.open) ? CHAT : OPEN_CHAT);
}
// A chat that is put away or deleted is not followed by another one.
watch(() => chats.open, (_, before) => {
  if (narrow.value && route.query.view === 'chat' && !isNew(before) && !chats.shown.some((c) => c.id === before)) void router.replace(CHAT);
});
</script>

<template>
  <ProjectInBar v-if="!narrow || view !== 'chat'" />
  <InBar v-if="!narrow || view === 'chat'" place="beside">
    <button v-if="!listed && !narrow" type="button" class="icon-btn" aria-label="Show chats" title="Show chats" @click="pane.fold(false)"><AppIcon name="sidebar" /></button>
    <!-- A new chat has no name yet, and nothing can be done with it. -->
    <ChatTitle v-if="!isNew(chats.open)" :chat="chats.open" />
  </InBar>
  <InBar v-if="narrow && view !== 'all'" place="tools">
    <RouterLink class="icon-btn" aria-label="All chats" title="All chats" :to="ALL_CHATS"><AppIcon name="history" /></RouterLink>
  </InBar>
  <main class="chat-page under-bar">
    <div v-if="listed" class="chat-page__list" :class="{ 'chat-page__list--alone': narrow }" :style="narrow ? undefined : { width: `${pane.width.value}px` }">
      <ChatList :alone="narrow" @close="pane.fold(true)" @chosen="chosen" />
    </div>
    <PaneEdge v-if="listed && !narrow" :edge="pane.edge" />
    <section v-if="!narrow || view !== 'all'" class="chat-page__chat" aria-label="Chat">
      <ConversationView :chat="narrow && view === 'start' ? NEW : chats.open" start="What should we work on?" home @sent="sent" />
    </section>
  </main>
</template>

<style scoped>
.chat-page {
  position: relative;
  display: flex;
  flex: 1;
  min-height: 0;
  overflow: hidden;
}
.chat-page__list {
  flex: none;
  min-height: 0;
  border-right: 1px solid var(--rule);
}
.chat-page__list--alone {
  --bg-sunk: var(--bg); /* it is the page, and no list beside one */
  flex: 1;
  min-width: 0;
  border-right: none;
}
.chat-page__chat {
  --talk-top: var(--under-bar);
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
</style>
