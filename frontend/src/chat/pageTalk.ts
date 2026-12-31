// The conversation of a page, which can have the list of the other chats in its place: what the address
// says of it, what other parts of the console want to say there, and where the cursor goes.
import { computed, nextTick, ref, watch } from 'vue';
import { onBeforeRouteLeave, useRoute, useRouter, type RouteLocationNormalized } from 'vue-router';
import { BOARD, taskIn } from '../lib/links';
import { ONE_PANE, PHONE, useMedia } from '../lib/useSize';
import { useOpenChat } from '../projects/openChat';
import { useUiStore } from '../stores/ui';
import { useIsBelow } from '../task/open/place';
import { useBarOnCard } from '../ui/bar';
import { useChatStore } from './chats';
import { usePageChat } from './chatWindow';
import { useOutgoing } from './outgoing';
import { isNew } from './talks';

/** Whose chats they are, and whether the page shows the conversation or, in a window without the room for both, what is beside it. */
export function usePageTalk(project: () => string, isOpen: () => boolean = () => true) {
  const route = useRoute();
  const router = useRouter();
  const chats = useChatStore();
  const ui = useUiStore();
  const phone = useMedia(PHONE);
  const narrow = useMedia(ONE_PANE);
  const isBelow = useIsBelow();

  // Wherever a link here has a task open, it does so over this page.
  onBeforeRouteLeave((to: RouteLocationNormalized) => {
    if (to.path !== BOARD || !taskIn(to)) return true;
    return { path: route.path, query: { ...(route.query.chat && { chat: route.query.chat }), ...to.query } };
  });

  const { nameOf, asksForNew } = useOpenChat(project);
  const history = computed(() => route.query.view === 'history');
  const inSight = computed(() => !isBelow.value && isOpen());
  usePageChat(() => !isBelow.value);
  useBarOnCard(() => inSight.value && !phone.value);

  const view = ref<{ focus: () => void } | null>(null);
  const wantsFocus = ref(false);
  watch([wantsFocus, () => inSight.value && !history.value], async ([wants, sees]) => {
    if (!wants || !sees) return;
    wantsFocus.value = false;
    await nextTick();
    view.value?.focus();
  }, { flush: 'post' });

  // Asked for in the navigation, from this page or from another one. On a phone the keyboard would
  // cover the ways to begin.
  watch(() => ui.newChat === project() && asksForNew.value && !isBelow.value, (asked) => {
    if (!asked) return;
    ui.newChat = null;
    if (!phone.value) wantsFocus.value = true;
  }, { immediate: true });

  /** The address of the page with the conversation in it, on a chat that is named. */
  function withChat(chat?: string) {
    const { view: _view, chat: named, tab, ...rest } = route.query;
    return { path: route.path, query: { ...rest, ...(!narrow.value && tab && { tab }), ...(chat ? { chat: nameOf(chat) } : named && { chat: named }) } };
  }
  function show(chat: string) {
    if (chat !== chats.open) chats.choose(chat);
    if (history.value || !inSight.value) void router.replace(withChat(chat));
  }
  /** One was pressed in the list. */
  function choose(chat: string) {
    void router.replace(withChat(chat));
    if (isNew(chat) && !phone.value) wantsFocus.value = true;
  }
  function toggleHistory() {
    if (!history.value) { void router.push({ path: route.path, query: { ...withChat().query, view: 'history' } }); return; }
    const to = router.resolve(withChat());
    if (router.options.history.state.back === to.fullPath) router.back();
    else void router.replace(to);
  }
  const { listed } = useOutgoing({
    active: () => !isBelow.value,
    choose: show,
    forSaying: () => { show(chats.open); return { key: chats.open, spec: '' }; },
    focus: () => { wantsFocus.value = true; },
  });

  return { isBelow, history, inSight, listed, view, withChat, choose, toggleHistory };
}
