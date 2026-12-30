// The chat that the page of a project shows: the one that the address names, or else the one of the
// project that was used last. The address follows when another one is opened.
import { computed, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { newestFirst } from '../chat/chatList';
import { useChatStore } from '../chat/chats';
import { isNew, NEW } from '../chat/talks';
import { projectLink } from '../lib/links';

const ADDRESS_OF_NEW = 'new';
/** The page of a project with a chat that begins with the next message. */
export const newChatLink = (project: string) => projectLink(project, ADDRESS_OF_NEW);

export function useOpenChat(project: () => string) {
  const route = useRoute();
  const router = useRouter();
  const chats = useChatStore();

  const named = computed(() => (typeof route.query.chat === 'string' ? route.query.chat : ''));
  /** The address asks for a new one, whatever was open before. */
  const asksForNew = computed(() => named.value === ADDRESS_OF_NEW);
  const nameOf = (chat: string) => (isNew(chat) ? ADDRESS_OF_NEW : chat);
  const isHere = (chat: string) => chats.shown.some((c) => c.id === chat);
  /** Without a name, a message that was begun is gone on with. */
  const usual = () => (isHere(chats.open) ? chats.open : chats.kept(NEW).text.trim() ? NEW : newestFirst(chats.shown)[0]?.id ?? NEW);

  const open = (chat: string) => { if (chat !== chats.open) chats.choose(chat); };

  const loaded = computed(() => !!chats.list.data.value);
  // The list brings back the chat of the last visit. The address leads before that is seen here.
  let led = false;
  watch([named, loaded], () => {
    led = loaded.value;
    if (!led) return;
    const chat = chats.find(named.value);
    if (asksForNew.value) open(NEW);
    // Whoever has the link does not know that the chat was moved.
    else if (chat && (chat.project ?? '') !== project()) void router.replace(projectLink(chat.project ?? '', chat.id));
    else open(chat ? chat.id : usual());
  }, { immediate: true });
  // Moved from here, it is not followed.
  watch(() => chats.find(chats.open)?.project ?? '', (of) => {
    if (led && !isNew(chats.open) && of !== project()) open(usual());
  });
  watch(() => chats.open, (now) => {
    if (led && named.value && named.value !== nameOf(now)) void router.replace({ query: { ...route.query, chat: nameOf(now) } });
  });

  return { nameOf, asksForNew };
}
