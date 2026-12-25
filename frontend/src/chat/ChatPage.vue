<script setup lang="ts">
// The Chat page: the list of the chats beside the one that is open. On a narrow
// screen the list lies over the chat and closes when one is chosen.
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { getStored, setStored } from '../lib/storage';
import AppIcon from '../ui/AppIcon.vue';
import { useLayer } from '../ui/layers';
import ChatList from './ChatList.vue';
import { useChatStore } from './chats';
import ChatTitle from './ChatTitle.vue';
import { usePageChat } from './chatWindow';
import ConversationView from './ConversationView.vue';
import { isNew } from './talks';
import { fitList, LIST_FOLDS, LIST_WIDTH, listWidth } from './listWidth';

const HIDDEN = 'wallfacer-chat-sessions-collapsed';
const WIDTH = 'wallfacer-chat-sessions-width';

const chats = useChatStore();
usePageChat(() => true);

const query = typeof window.matchMedia === 'function' ? window.matchMedia('(max-width: 900px)') : null;
const narrow = ref(!!query?.matches);
const onQuery = () => { narrow.value = !!query?.matches; };
query?.addEventListener('change', onQuery);
onBeforeUnmount(() => query?.removeEventListener('change', onQuery));

const hidden = ref(getStored(HIDDEN) === '1');
watch(hidden, (on) => setStored(HIDDEN, on ? '1' : '0'));
const over = ref(false);
const shown = computed({
  get: () => (narrow.value ? over.value : !hidden.value),
  set: (on) => { if (narrow.value) over.value = on; else hidden.value = !on; },
});
const canShow = computed(() => !shown.value || narrow.value);
// A new chat has no name yet, and nothing can be done with it.
const hasHead = computed(() => canShow.value || !isNew(chats.open));
const panel = ref<HTMLElement | null>(null);
useLayer(panel, () => narrow.value && over.value, { modal: true, close: () => { over.value = false; } });

// --- The width of the list -----------------------------------------------------

const width = ref(listWidth(getStored(WIDTH)));
let endDrag: (() => void) | null = null;
function resize(e: PointerEvent) {
  e.preventDefault();
  const [from, x] = [width.value, e.clientX];
  const move = (ev: PointerEvent) => {
    const to = from + ev.clientX - x;
    if (to < LIST_FOLDS) { endDrag?.(); hidden.value = true; } else width.value = fitList(to);
  };
  endDrag = () => {
    window.removeEventListener('pointermove', move);
    window.removeEventListener('pointerup', endDrag!);
    window.removeEventListener('pointercancel', endDrag!);
    endDrag = null;
    setStored(WIDTH, String(width.value));
  };
  window.addEventListener('pointermove', move);
  window.addEventListener('pointerup', endDrag);
  window.addEventListener('pointercancel', endDrag);
}
function resizeBy(step: number) {
  width.value = fitList(width.value + step);
  setStored(WIDTH, String(width.value));
}
onBeforeUnmount(() => endDrag?.());
</script>

<template>
  <main class="chat-page under-bar">
    <div v-if="narrow && shown" class="chat-page__scrim" aria-hidden="true" @click="shown = false" />
    <div
      v-if="shown" ref="panel" class="chat-page__list" :class="{ 'chat-page__list--over': narrow }" :style="narrow ? undefined : { width: `${width}px` }"
      :role="narrow ? 'dialog' : undefined" :aria-modal="narrow || undefined" :aria-label="narrow ? 'Chats' : undefined" tabindex="-1"
    >
      <ChatList @close="shown = false" @chosen="over = false" />
    </div>
    <div
      v-if="shown && !narrow" class="chat-page__edge" role="separator" aria-orientation="vertical" aria-label="Width of the list" tabindex="0"
      :aria-valuenow="width" :aria-valuemin="LIST_WIDTH.min" :aria-valuemax="LIST_WIDTH.max"
      @pointerdown="resize" @keydown.left.prevent="resizeBy(-16)" @keydown.right.prevent="resizeBy(16)"
    />
    <section class="chat-page__chat" :class="{ 'has-head': hasHead }" aria-label="Chat">
      <header v-if="hasHead" class="chat-page__head frost">
        <button v-if="canShow" type="button" class="icon-btn sm" aria-label="Show the chats" title="Show the chats" @click="shown = true"><AppIcon name="sidebar" /></button>
        <ChatTitle v-if="!isNew(chats.open)" :chat="chats.open" />
      </header>
      <ConversationView :chat="chats.open" start="What should we work on?" />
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
.chat-page__edge {
  flex: none;
  width: 6px;
  margin: 0 -3px;
  z-index: 2;
  cursor: col-resize;
  touch-action: none;
}
.chat-page__edge:hover,
.chat-page__edge:focus-visible {
  outline: none;
  background: var(--accent-line);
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
