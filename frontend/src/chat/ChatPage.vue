<script setup lang="ts">
// The Chat page: the list of the chats beside the one that is open, whose name is in the
// bar. On a narrow screen it is the list or the chat, whichever the address asks for.
import { computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { CHAT, OPEN_CHAT } from '../lib/links';
import { NARROW, useMedia } from '../lib/useSize';
import ProjectInBar from '../projects/ProjectInBar.vue';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, useOneThing } from '../ui/bar';
import FootButton from '../ui/FootButton.vue';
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
const talking = computed(() => route.query.view === 'chat');
useOneThing(() => (talking.value ? { label: 'All chats', to: CHAT } : undefined));

const pane = usePaneWidth({ width: 'wallfacer-chat-sessions-width', folded: 'wallfacer-chat-sessions-collapsed' }, 248);
const listed = computed(() => (narrow.value ? !talking.value : !pane.folded.value));

function talk() {
  if (narrow.value) void router.push(OPEN_CHAT);
}
function begin() {
  chats.choose(NEW);
  talk();
}
// A chat that is put away or deleted is not followed by another one.
watch(() => chats.open, (_, before) => {
  if (narrow.value && talking.value && !isNew(before) && !chats.shown.some((c) => c.id === before)) void router.replace(CHAT);
});
</script>

<template>
  <template v-if="!narrow || talking">
    <ProjectInBar v-if="!barIsTight" />
    <InBar place="beside">
      <button v-if="!listed && !narrow" type="button" class="icon-btn" aria-label="Show chats" title="Show chats" @click="pane.fold(false)"><AppIcon name="sidebar" /></button>
      <!-- A new chat has no name yet, and nothing can be done with it. A tight bar would show no word at all. -->
      <ChatTitle v-if="!isNew(chats.open)" :chat="chats.open" />
      <span v-else-if="barIsTight" class="chat-page__new">New chat</span>
    </InBar>
  </template>
  <FootButton v-else label="New chat" @press="begin">
    <InBar place="tools"><button type="button" class="icon-btn" aria-label="New chat" title="New chat" @click="begin"><AppIcon name="add" /></button></InBar>
  </FootButton>
  <main class="chat-page under-bar">
    <div v-if="listed" class="chat-page__list" :class="{ 'chat-page__list--alone': narrow }" :style="narrow ? undefined : { width: `${pane.width.value}px` }">
      <ChatList :alone="narrow" @close="pane.fold(true)" @chosen="talk"><ProjectInBar v-if="narrow" class="chat-page__project" /></ChatList>
    </div>
    <PaneEdge v-if="listed && !narrow" :edge="pane.edge" />
    <section v-if="!narrow || talking" class="chat-page__chat" aria-label="Chat">
      <ConversationView :chat="chats.open" start="What should we work on?" home />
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
.chat-page__new {
  color: var(--ink-2);
}
.chat-page__project {
  padding-top: 8px;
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
