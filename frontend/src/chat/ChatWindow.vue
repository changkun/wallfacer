<script setup lang="ts">
// The chat, floating over the page. The page behind stays in reach: this is a
// window, not a dialog.
import { computed, watch } from 'vue';
import { storeToRefs } from 'pinia';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { hint } from '../ui/shortcuts';
import { useAgentStore } from './agentSession';
import { useChatSession } from './useChatSession';
import { useChatWindowStore } from './chatWindow';
import { useWindowFrame, type Edges } from './windowFrame';
import ChatMessageList from './ChatMessageList.vue';
import ChatComposer from './ChatComposer.vue';
import ChatModelBadge from './ChatModelBadge.vue';

const NEW = 'new';
const HANDLES: Exclude<Edges, ''>[] = ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw'];

const { threads, threadOrder, activeThreadId } = storeToRefs(useAgentStore());
const chat = useChatSession();
const chatWindow = useChatWindowStore();
const { style, drag } = useWindowFrame();

const name = computed(() =>
  chat.draft.value ? 'New chat' : ((activeThreadId.value && threads.value[activeThreadId.value]?.name) || 'Chat'));
const chats = computed<MenuItem[]>(() => [
  ...threadOrder.value.map((id) => ({
    id,
    label: threads.value[id]?.name || 'Chat',
    checked: !chat.draft.value && id === activeThreadId.value,
    hint: id !== activeThreadId.value && threads.value[id]?.unread ? 'new reply' : undefined,
  })),
  { id: NEW, label: 'New chat', icon: 'add', separated: threadOrder.value.length > 0 },
]);

function pick(id: string) {
  void (id === NEW ? chat.createThread() : chat.switchToThread(id));
}

watch(() => chatWindow.outbox.length, () => {
  for (const text of chatWindow.outbox.splice(0)) void chat.sendMessage(text);
}, { immediate: true });
</script>

<template>
  <section class="chat-window" :style="style" aria-label="Chat">
    <header class="chat-window-header" @pointerdown.self="drag($event, '')">
      <div class="chat-window-session" @pointerdown.self="drag($event, '')">
        <AppMenu :items="chats" label="Chats" align="start" button-class="btn sm ghost chat-window-name" @select="pick">
          <span>{{ name }}</span><AppIcon name="chevron-down" :size="12" />
        </AppMenu>
      </div>
      <ChatModelBadge :model="chat.primaryModel.value" />
      <button type="button" class="icon-btn sm" aria-label="Close the chat" :title="`Close the chat (${hint('chat')})`" @click="chatWindow.show(false)">
        <AppIcon name="close" />
      </button>
    </header>

    <ChatMessageList :session="chat" />
    <ChatComposer
      :streaming="chat.streaming.value"
      variant="compact"
      @send="(text, harness) => chat.sendMessage(text, { harness })"
      @interrupt="chat.onInterrupt"
    />

    <span
      v-for="edges in HANDLES" :key="edges"
      class="chat-window-rz" :class="[`chat-window-rz-${edges}`, { 'chat-window-rz-c': edges.length === 2 }]"
      @pointerdown.stop="drag($event, edges)"
    />
  </section>
</template>

<style scoped>
.chat-window {
  position: fixed;
  display: flex;
  flex-direction: column;
  background: var(--bg);
  border: 1px solid var(--rule);
  border-radius: var(--r-xl);
  box-shadow: var(--sh-pop);
  overflow: hidden;
  z-index: 8;
  animation: chat-window-pop 200ms var(--ease-fluid);
}

@keyframes chat-window-pop {
  from { opacity: 0; transform: scale(0.96); }
  to { opacity: 1; transform: scale(1); }
}

.chat-window-header {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-bottom: 1px solid var(--rule);
  cursor: grab;
  user-select: none;
  touch-action: none;
}
.chat-window-header:active { cursor: grabbing; }

.chat-window-session {
  flex: 1;
  min-width: 0;
}

.chat-window-session :deep(.chat-window-name) {
  max-width: 100%;
}
.chat-window-session :deep(.chat-window-name) > span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Resize handles line the edges and corners. Kept inside the frame so the
   window's `overflow: hidden` (for the rounded corners) doesn't clip them. */
.chat-window-rz { position: absolute; z-index: 2; touch-action: none; }
.chat-window-rz-n { top: 0; left: 0; right: 0; height: 6px; cursor: ns-resize; }
.chat-window-rz-s { bottom: 0; left: 0; right: 0; height: 6px; cursor: ns-resize; }
.chat-window-rz-e { top: 0; bottom: 0; right: 0; width: 6px; cursor: ew-resize; }
.chat-window-rz-w { top: 0; bottom: 0; left: 0; width: 6px; cursor: ew-resize; }
/* Corners sit above the edges so their directional cursor wins on overlap. */
.chat-window-rz-c { width: 14px; height: 14px; z-index: 3; }
.chat-window-rz-ne { top: 0; right: 0; cursor: nesw-resize; }
.chat-window-rz-nw { top: 0; left: 0; cursor: nwse-resize; }
.chat-window-rz-sw { bottom: 0; left: 0; cursor: nesw-resize; }
.chat-window-rz-se {
  bottom: 0;
  right: 0;
  cursor: nwse-resize;
  background:
    linear-gradient(135deg, transparent 50%, var(--ink-4) 50%, var(--ink-4) 60%, transparent 60%, transparent 70%, var(--ink-4) 70%, var(--ink-4) 80%, transparent 80%);
  opacity: 0.5;
}
.chat-window-rz-se:hover { opacity: 0.9; }

@media (prefers-reduced-motion: reduce) {
  .chat-window { animation: none; }
}
</style>
