<script setup lang="ts">
// The Chat page: the list of the chats beside the one that is open. On a narrow
// screen the list lies over the chat and closes when one is chosen.
import { computed, ref } from 'vue';
import { useMedia } from '../lib/useSize';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import PaneEdge from '../ui/PaneEdge.vue';
import { usePaneWidth } from '../ui/paneWidth';
import ChatList from './ChatList.vue';
import { useChatStore } from './chats';
import ChatTitle from './ChatTitle.vue';
import { usePageChat } from './chatWindow';
import ConversationView from './ConversationView.vue';
import { isNew } from './talks';

const chats = useChatStore();
usePageChat(() => true);

const narrow = useMedia('(max-width: 900px)');

const pane = usePaneWidth({ width: 'wallfacer-chat-sessions-width', folded: 'wallfacer-chat-sessions-collapsed' }, 248);
const over = ref(false);
const shown = computed({
  get: () => (narrow.value ? over.value : !pane.folded.value),
  set: (on) => { if (narrow.value) over.value = on; else pane.fold(!on); },
});
const canShow = computed(() => !shown.value || narrow.value);
// A new chat has no name yet, and nothing can be done with it.
const hasHead = computed(() => canShow.value || !isNew(chats.open));
const panel = ref<HTMLElement | null>(null);
useLayer(panel, () => narrow.value && over.value, { modal: true, close: () => { over.value = false; } });
</script>

<template>
  <main class="chat-page under-bar">
    <div v-if="narrow && shown" class="chat-page__scrim" aria-hidden="true" @click="shown = false" />
    <div
      v-if="shown" ref="panel" class="chat-page__list" :class="{ 'chat-page__list--over': narrow }" :style="narrow ? undefined : { width: `${pane.width.value}px` }"
      :role="narrow ? 'dialog' : undefined" :aria-modal="narrow || undefined" :aria-label="narrow ? 'Chats' : undefined" tabindex="-1"
    >
      <ChatList @close="shown = false" @chosen="over = false" />
    </div>
    <PaneEdge v-if="shown && !narrow" :edge="pane.edge" />
    <section class="chat-page__chat" :class="{ 'has-head': hasHead }" aria-label="Chat">
      <header v-if="hasHead" class="chat-page__head frost">
        <button v-if="canShow" type="button" class="icon-btn sm" aria-label="Show the chats" title="Show the chats" @click="shown = true"><AppIcon name="sidebar" /></button>
        <ChatTitle v-if="!isNew(chats.open)" :chat="chats.open" />
      </header>
      <ConversationView :chat="chats.open" start="What should we work on?" wall />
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
.chat-page__list--over {
  position: absolute;
  inset: 0 auto 0 0;
  z-index: 5;
  width: min(300px, 85%);
  outline: none;
  background: var(--bg-sunk);
  box-shadow: var(--sh-pop);
}
.chat-page__scrim {
  position: absolute;
  inset: 0;
  z-index: 4;
  background: color-mix(in srgb, var(--ink) 25%, transparent);
}
.chat-page__chat {
  --talk-top: var(--under-bar);
  position: relative;
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.chat-page__chat.has-head {
  --talk-top: calc(var(--under-bar) + 40px);
}
.chat-page__head {
  position: absolute;
  inset: var(--under-bar) 0 auto;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  padding: 0 16px;
}
</style>
