<script setup lang="ts">
// The chat, floating over the page. The page behind stays in reach: this is a
// window, not a dialog.
import { computed, nextTick, ref, watch } from 'vue';
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import { useFootPlace } from '../ui/foot';
import FootPlace from '../ui/FootPlace.vue';
import { focusPlace, giveFocusBack, type FocusPlace } from '../ui/keptFocus';
import { layerOpen } from '../ui/layers';
import { useAction } from '../ui/action';
import { hint } from '../ui/shortcuts';
import { useWindowChat } from './about';
import { useChatStore } from './chats';
import ChatTitle from './ChatTitle.vue';
import { useChatWindowStore } from './chatWindow';
import ConversationView from './ConversationView.vue';
import { useOutgoing } from './outgoing';
import { useSubjectStore, withSubject, type Subject } from './subject';
import { useWindowFrame, type Edges } from './windowFrame';

const HANDLES: Exclude<Edges, ''>[] = ['n', 's', 'e', 'w', 'ne', 'nw', 'se', 'sw'];

const { foot, room } = useFootPlace();
const chats = useChatStore();
const chatWindow = useChatWindowStore();
const { style, drag, movable } = useWindowFrame();
const { key, choose, onOpened, forSaying } = useWindowChat();
const visible = computed(() => chatWindow.open && !chatWindow.pageHasChat);

// Opened by a press or a key, the window takes the focus and gives it back.
const talk = ref<InstanceType<typeof ConversationView> | null>(null);
let cameFrom: FocusPlace | null = null;
watch(visible, async (on) => {
  if (!on) {
    if (cameFrom) giveFocusBack(cameFrom);
    cameFrom = null;
    return;
  }
  cameFrom = focusPlace();
  if (!cameFrom) return;
  await nextTick();
  talk.value?.focus();
}, { immediate: true, flush: 'post' });
function onEscape(e: KeyboardEvent) {
  if (e.defaultPrevented || layerOpen()) return;
  e.preventDefault();
  chatWindow.show(false);
}

// Another screen has something to say, or has begun a message.
const { listed } = useOutgoing({ active: () => !chatWindow.pageHasChat, choose, forSaying, focus: () => talk.value?.focus() });
watch([() => chatWindow.opened, listed], ([opened, ready]) => {
  if (!opened || !ready) return;
  chatWindow.opened = false;
  onOpened();
}, { immediate: true });

// What was attached stays with a message that is begun, also when the page shows something else.
const subject = useSubjectStore();
const keeping = useAction(async (to: string, it: Subject) => {
  const { text, files } = await withSubject({ text: '' }, it);
  const { text: written, files: chosen } = chats.kept(to);
  chats.keep(to, { text: [written.trimEnd(), text].filter(Boolean).join('\n\n'), files: [...chosen, ...files] });
}, { failed: t('The attachment was not added to the message.') });
watch(() => subject.left, (it) => {
  const { text, files } = chats.kept(key.value);
  if (it && (text.trim() || files.length)) void keeping.run(key.value, it);
}, { flush: 'sync' });
</script>

<template>
  <section class="chat-window" :style="[style, room]" aria-label="Chat" @keydown.esc="onEscape">
    <header class="chat-window-header cover cover--head" :class="{ movable }" @pointerdown.self="drag($event, '')">
      <ChatTitle :chat="key" @choose="choose" @pointerdown.self="drag($event, '')" />
      <button type="button" class="icon-btn sm" aria-label="Close chat" :title="t('Close chat ({0})', hint('chat'))" @click="chatWindow.show(false)">
        <AppIcon name="close" />
      </button>
    </header>
    <ConversationView ref="talk" class="chat-window-talk" :chat="key" :visible="visible" start="What should we work on?" />
    <FootPlace :of="foot" />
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
  border-radius: var(--r-float);
  box-shadow: var(--sh-pop);
  overflow: hidden;
  container-type: inline-size;
  z-index: 8;
  animation: rise var(--dur-in) var(--ease-fluid);
}

.chat-window-header {
  position: absolute;
  inset: 0 0 auto;
  display: flex;
  align-items: center;
  gap: 8px;
  height: 40px;
  padding: 0 15px;
  user-select: none;
}
.movable { cursor: grab; touch-action: none; }
.movable:active { cursor: grabbing; }

/* So narrow a window shows at once when the field has more room at its sides than below it.
   100cqw is the width of the window, and 100% what the scrollbar leaves of it. */
.chat-window-talk {
  --talk-side: 12px;
  --talk-below: 12px;
  --talk-bar: calc((100cqw - 100%) / 2);
  --talk-inset: 14px; /* in line with the title and with what is written in the field */
  --talk-size: var(--fs-base);
  --talk-top: 40px;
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
</style>
