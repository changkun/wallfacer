// How the person likes to send: with which harness, and with which key.
import { defineStore } from 'pinia';
import { computed, ref } from 'vue';
import { harnessChoices } from '../harness/choices';
import { getStored, setStored } from '../lib/storage';
import { useConfigStore } from '../stores/config';
import { isMac } from '../ui/shortcuts';

const HARNESS = 'wallfacer-chat-harness';
const SEND_WITH = 'wallfacer-chat-send-mode';

/** The two keys as they are written on this computer. */
export const ENTER = isMac() ? '↩' : 'Enter';
export const MOD_ENTER = isMac() ? '⌘↩' : 'Ctrl+Enter';

export type SendWith = 'enter' | 'cmd-enter';

export const useChatPrefs = defineStore('chatPrefs', () => {
  const config = useConfigStore();
  const chosen = ref(getStored(HARNESS) ?? '');
  // Topos runs inside the server and works on tasks only.
  const harnesses = computed(() => harnessChoices(config.server).filter((h) => h.value !== 'topos'));
  /** The chosen harness while it can be used, else the one of the settings, else any; '' before the settings are there. */
  const harness = computed({
    get() {
      if (!config.server) return '';
      const usable = harnesses.value.filter((h) => !h.disabled).map((h) => h.value);
      return [chosen.value, config.server.default_sandbox].find((h) => usable.includes(h)) ?? usable[0] ?? '';
    },
    set(id: string) { chosen.value = id; setStored(HARNESS, id); },
  });

  const mode = ref<SendWith>(getStored(SEND_WITH) === 'cmd-enter' ? 'cmd-enter' : 'enter');
  const sendWith = computed({
    get: () => mode.value,
    set(to: SendWith) { mode.value = to; setStored(SEND_WITH, to); },
  });
  return { harnesses, harness, sendWith };
});
