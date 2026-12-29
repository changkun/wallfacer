// A spec that a message, or the answer to it, has made is opened: it is what comes next, and
// the next message is about it.
import { watch } from 'vue';
import type { ChatMessage } from '../api/types';
import { useSpecStore } from '../stores/specs';
import { useChatStore } from './chats';

/** Opens the specs that are made in the chat that is in sight. Those of messages from before stay closed. */
export function useNewSpecs(chat: () => string, visible: () => boolean) {
  const chats = useChatStore();
  const specs = useSpecStore();

  async function open(messages: ChatMessage[]) {
    const made = messages.flatMap((m) => m.new_specs ?? [])[0];
    if (!made) return;
    await specs.fetchTree();
    if (visible()) specs.focusSpec(made.path, made.folder);
  }

  // At once, while the talk still knows that a chat begins with this message.
  watch(() => [chat(), chats.talk(chat()).history.data.value] as const, ([key, now], [was, before]) => {
    if (key !== was || !now || !visible()) return;
    const known = before?.length ?? (chats.talk(key).sent ? 0 : now.length);
    void open(now.slice(known));
  }, { flush: 'sync' });
}
