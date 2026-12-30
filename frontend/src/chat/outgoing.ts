// What another screen has to say in the chat: a message to send, or the beginning of one. The
// part of the console that shows the chat takes it, which is the page or else the window.
import { computed, nextTick, watch } from 'vue';
import { t } from '../i18n';
import { reason } from '../ui/action';
import { useToastStore } from '../ui/toast';
import { useChatStore } from './chats';
import { useChatWindowStore } from './chatWindow';
import { isNewSpec, NEW_SPEC, wordsOf } from './commands';
import { useChatPrefs } from './prefs';
import { NEW } from './talks';

interface Shows {
  /** Whether it is this part that shows the chat now. */
  active: () => boolean;
  choose: (chat: string) => void;
  /** Shows the chat for what is said about the page, and tells which it is and what it is about. */
  forSaying: () => { key: string; spec: string };
  focus: () => void;
}

/** Two messages in one. The command of the second holds for both, and stands first or it would not be one. */
function together(first: string, then: string): string {
  const words = [wordsOf(first).trimEnd(), wordsOf(then)].filter(Boolean).join('\n\n');
  return isNewSpec(then) ? NEW_SPEC + words : words;
}

export function useOutgoing({ active, choose, forSaying, focus }: Shows) {
  const chats = useChatStore();
  const chatWindow = useChatWindowStore();
  const prefs = useChatPrefs();
  const toasts = useToastStore();

  // Which chat belongs to what is known once the list is there.
  const listed = computed(() => !!chats.list.data.value || !!chats.list.error.value);
  watch([() => chatWindow.outbox.length, listed, active], async ([waiting, ready, mine]) => {
    if (!waiting || !ready || !mine) return;
    for (const { text, files, fresh } of chatWindow.outbox.splice(0)) {
      if (fresh) choose(NEW);
      const { key: to, spec } = fresh ? { key: NEW, spec: '' } : forSaying();
      try {
        await chats.send(to, { text, files, model: prefs.model, spec });
      } catch (e) {
        toasts.push(t('The message was not sent. {0}', reason(e)), { kind: 'error' });
      }
    }
  }, { immediate: true });

  // What the person has not sent yet stands before what is begun.
  watch([() => chatWindow.begun, active], async ([begun, mine]) => {
    if (!begun || !mine) return;
    chatWindow.begun = null;
    choose(NEW);
    const { text, files } = chats.kept(NEW);
    chats.keep(NEW, { text: together(text, begun.text), files: [...files, ...begun.files ?? []] });
    await nextTick();
    focus();
  }, { immediate: true, flush: 'post' });
  return { listed };
}
