<script setup lang="ts">
// The chat, floating over the page. The page behind stays in reach: this is a
// window, not a dialog.
import { computed, nextTick, ref, watch } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { layerOpen } from '../ui/layers';
import { useToastStore } from '../ui/toast';
import { reason } from '../ui/action';
import { hint } from '../ui/shortcuts';
import { useWindowChat } from './about';
import { useChatStore } from './chats';
import ChatStart from './ChatStart.vue';
import ChatTitle from './ChatTitle.vue';
import { useChatWindowStore } from './chatWindow';
import ConversationView from './ConversationView.vue';
import { useChatPrefs } from './prefs';
import { useWindowFrame, type Edges } from './windowFrame';

const HANDLES: Exclude<Edges, ''>[] = ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw'];

const chats = useChatStore();
const prefs = useChatPrefs();
const toasts = useToastStore();
const chatWindow = useChatWindowStore();
const { style, drag, movable } = useWindowFrame();
const { key, choose, forSaying } = useWindowChat();
const visible = computed(() => chatWindow.open && !chatWindow.pageHasChat);

// Opened by a press or a key, the window takes the focus and gives it back.
const talk = ref<InstanceType<typeof ConversationView> | null>(null);
let cameFrom: Element | null = null;
watch(visible, async (on) => {
  if (!on) {
    if (cameFrom instanceof HTMLElement && cameFrom.isConnected) cameFrom.focus();
    cameFrom = null;
    return;
  }
  cameFrom = document.activeElement;
  if (!cameFrom || cameFrom === document.body) return;
  await nextTick();
  talk.value?.focus();
}, { immediate: true, flush: 'post' });
function onEscape(e: KeyboardEvent) {
  if (e.defaultPrevented || layerOpen()) return;
  e.preventDefault();
  chatWindow.show(false);
}

// Another screen has something to say. Which chat it belongs in is known once the list is there.
watch([() => chatWindow.outbox.length, () => !!chats.list.data.value || !!chats.list.error.value], async ([waiting, ready]) => {
  if (!waiting || !ready) return;
  for (const text of chatWindow.outbox.splice(0)) {
    const { key: to, spec } = forSaying();
    try {
      await chats.send(to, { text, harness: prefs.harness, spec });
    } catch (e) {
      toasts.push(`The message was not sent. ${reason(e)}`, { kind: 'error' });
    }
  }
}, { immediate: true });
</script>

<template>
  <section class="chat-window" :style="style" aria-label="Chat" @keydown.esc="onEscape">
    <header class="chat-window-header" :class="{ movable }" @pointerdown.self="drag($event, '')">
      <ChatTitle :chat="key" switcher @choose="choose" @pointerdown.self="drag($event, '')" />
      <button type="button" class="icon-btn sm" aria-label="Close the chat" :title="`Close the chat (${hint('chat')})`" @click="chatWindow.show(false)">
        <AppIcon name="close" />
      </button>
    </header>
    <ConversationView ref="talk" class="chat-window-talk" :chat="key" :visible="visible">
      <template #start="{ begin }"><ChatStart title="What should we work on?" @begin="begin" /></template>
    </ConversationView>
    <template v-if="movable">
      <span
        v-for="edges in HANDLES" :key="edges"
        class="chat-window-rz" :class="[`chat-window-rz-${edges}`, { 'chat-window-rz-c': edges.length === 2 }]"
        @pointerdown.stop="drag($event, edges)"
      />
    </template>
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
  user-select: none;
}
.movable { cursor: grab; touch-action: none; }
.movable:active { cursor: grabbing; }

.chat-window-talk {
  --talk-side: 12px;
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
