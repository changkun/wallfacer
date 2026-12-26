// How the person likes to send: to which model, and with which key.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { getStored, setStored } from '../lib/storage';
import { isReady } from '../models/models';
import { useConfigStore } from '../stores/config';
import { isMac } from '../ui/shortcuts';

const MODEL = 'wallfacer-chat-model';
const SEND_WITH = 'wallfacer-chat-send-mode';

/** The two keys as they are written on this computer. */
export const ENTER = isMac() ? '↩' : 'Enter';
export const MOD_ENTER = isMac() ? '⌘↩' : 'Ctrl+Enter';

export type SendWith = 'enter' | 'cmd-enter';

export const useChatPrefs = defineStore('chatPrefs', () => {
  const config = useConfigStore();
  const chosen = ref(getStored(MODEL) ?? '');
  /** The chosen model while agents can run on it, else '', which leaves it to the settings. */
  const model = computed({
    get: () => (isReady(config.server, chosen.value) ? chosen.value : ''),
    set(to: string) { chosen.value = to; setStored(MODEL, to); },
  });

  const mode = ref<SendWith>(getStored(SEND_WITH) === 'cmd-enter' ? 'cmd-enter' : 'enter');
  const sendWith = computed({
    get: () => mode.value,
    set(to: SendWith) { mode.value = to; setStored(SEND_WITH, to); },
  });
  return { model, sendWith };
});
