// The chats that belong to no project, as the navigation lists them below the pages, each a way to its page.
import { computed } from 'vue';
import { useRoute } from 'vue-router';
import type { ChatSession } from '../api/types';
import { CHAT } from '../lib/links';
import { FIRST } from '../projects/projects';
import type { PageSign } from '../ui/pageSign';
import { newestFirst } from './chatList';
import { useChatStore } from './chats';
import { useChatStates } from './outcome';
import { isNew } from './talks';

export interface ChatRow {
  chat: ChatSession;
  name: string;
  /** That the agent answers, that an answer was not seen, or that a task of it waits. */
  sign?: PageSign;
  /** It is the one on screen. */
  current: boolean;
}

const MOST = 8;

export function useChatRows() {
  const route = useRoute();
  const chats = useChatStore();
  const stateOf = useChatStates();

  // One about the text of a task is found at the task.
  const loose = computed(() => newestFirst(chats.chats.filter((c) => (c.project ?? FIRST) === FIRST && c.mode !== 'task')));
  const isHere = computed(() => route.path === CHAT);
  const isListed = computed(() => isHere.value && route.query.view === 'history');
  function signOf(id: string): PageSign | undefined {
    const state = stateOf(id);
    return state?.is && { text: state.text, runs: state.is === 'runs', waits: state.is === 'waits' };
  }
  const rows = computed(() => loose.value.slice(0, MOST).map((chat): ChatRow => ({
    chat, name: chats.nameOf(chat.id), sign: signOf(chat.id), current: isHere.value && !isListed.value && chats.open === chat.id,
  })));
  /** The page shows a chat that begins with the next message. */
  const begins = computed(() => isHere.value && !isListed.value && isNew(chats.open));
  return {
    rows, begins,
    more: computed(() => loose.value.length > MOST),
    /** The page shows the list of all of them, or one that has no row here. */
    listed: computed(() => isListed.value || (isHere.value && !begins.value && !rows.value.some((r) => r.current))),
  };
}
