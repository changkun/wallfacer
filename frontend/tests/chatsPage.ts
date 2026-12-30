// A page with the open chat and the list of all of them, for tests of the conversation itself.
import { defineComponent, h } from 'vue';
import ChatHistory from '../src/chat/ChatHistory.vue';
import { useChatStore } from '../src/chat/chats';
import { usePageChat } from '../src/chat/chatWindow';
import ConversationView from '../src/chat/ConversationView.vue';

export const ChatsPage = defineComponent(() => {
  const chats = useChatStore();
  usePageChat(() => true);
  return () => [
    h('h2', { class: 'open-chat' }, chats.nameOf(chats.open)),
    h(ChatHistory, { onChoose: chats.choose }),
    h(ConversationView, { chat: chats.open, start: 'What should we work on?', above: true }),
  ];
});
/** The name of the chat that is open. */
export const openName = () => document.querySelector('.open-chat')!.textContent;
