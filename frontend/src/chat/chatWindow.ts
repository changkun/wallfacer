// The chat window that floats over the pages. Any page can open it, and hand
// it something to say; ChatWindow.vue is the window itself.
import { defineStore } from 'pinia';
import { onScopeDispose, ref, watchEffect } from 'vue';
import { getStored, setStored } from '../lib/storage';

const KEY = 'wallfacer-chat-window-open';

export const useChatWindowStore = defineStore('chatWindow', () => {
  const open = ref(getStored(KEY) === 'true');
  // Messages other screens want sent; the window takes them.
  const outbox = ref<string[]>([]);
  // The page on screen has a chat of its own, and a second one beside it would
  // write into the same session.
  const pageHasChat = ref(false);

  function show(on = true) {
    open.value = on;
    setStored(KEY, String(on));
  }
  function toggle() { show(!open.value); }
  function say(text: string) {
    outbox.value.push(text);
    show();
  }

  return { open, outbox, pageHasChat, show, toggle, say };
});

/** Tells the console that the page on screen shows the chat itself while has() is true. */
export function usePageChat(has: () => boolean) {
  const store = useChatWindowStore();
  watchEffect(() => { store.pageHasChat = has(); });
  onScopeDispose(() => { store.pageHasChat = false; });
}
