// The chat window that floats over the pages. Any page can open it, and hand
// it something to say; ChatWindow.vue is the window itself.
import { defineStore } from 'pinia';
import { onScopeDispose, ref, watchEffect } from 'vue';
import type { AttachedFile } from '../api/types';
import { getStored, setStored } from '../lib/storage';
import { useSubjectStore } from './subject';

const KEY = 'wallfacer-chat-window-open';

/** The beginning of a message that the person goes on with. */
export interface Begun { text: string; files?: AttachedFile[] }

/** What another screen wants sent: in a chat of its own, or in the one about what the page shows. */
interface Outgoing extends Begun { fresh: boolean }

export const useChatWindowStore = defineStore('chatWindow', () => {
  const open = ref(getStored(KEY) === 'true');
  // Messages other screens want sent; whoever shows the chat takes them, see outgoing.ts.
  const outbox = ref<Outgoing[]>([]);
  const begun = ref<Begun | null>(null);
  /** The person has just opened it. The window shows the chat about what is on the page then. */
  const opened = ref(false);
  // The page on screen has a chat of its own, and a second one beside it would
  // write into the same session.
  const pageHasChat = ref(false);

  function show(on = true) {
    open.value = on;
    setStored(KEY, String(on));
  }
  /** For the chat button, its key and its command: opens the window with what the page shows attached, or closes it. */
  function toggle() {
    if (!open.value) useSubjectStore().attach();
    opened.value = !open.value;
    show(!open.value);
  }
  /** Shows the chat where it is: on a page that has it there is no window to open. */
  function reveal() { if (!pageHasChat.value) show(); }
  function say(text: string) {
    outbox.value.push({ text, fresh: false });
    reveal();
  }
  /** Sends the first message of a new chat. */
  function ask(message: Begun) {
    outbox.value.push({ ...message, fresh: true });
    reveal();
  }
  /** Opens a new chat with this in its field. Nothing is sent before the person does. */
  function begin(message: Begun) {
    begun.value = message;
    reveal();
  }

  return { open, outbox, begun, opened, pageHasChat, show, toggle, say, ask, begin };
});

/** Tells the console that the page on screen shows the chat itself while has() is true. */
export function usePageChat(has: () => boolean) {
  const store = useChatWindowStore();
  watchEffect(() => { store.pageHasChat = has(); });
  onScopeDispose(() => { store.pageHasChat = false; });
}
