// Speaking in place of typing. This folder knows neither the microphone nor the server:
// the frame of the console says here how somebody is listened to, while something is
// chosen that writes down what is said.
import { defineStore } from 'pinia';
import { onScopeDispose, ref, shallowRef } from 'vue';
import { useAction } from './action';
import { t } from '../i18n';

export interface Speaking {
  /** Lets go of the microphone and gives the text. */
  text: () => Promise<string>;
  /** Lets go of the microphone and of what was said. */
  drop: () => void;
}

export const useDictationStore = defineStore('dictation', () => {
  /** Begins to listen. Null while that cannot be done here. */
  const listen = shallowRef<(() => Promise<Speaking>) | null>(null);
  return { listen };
});

/** The server takes this much, in seconds. */
const LONGEST = 300;

/** Listens between two presses, and gives the text of what was said to put. */
export function useDictation(put: (text: string) => void, longest = LONGEST) {
  const store = useDictationStore();
  const state = ref<'off' | 'asking' | 'listening' | 'writing'>('off');
  const seconds = ref(0);
  let speaking: Speaking | null = null;
  let timer: ReturnType<typeof setInterval> | undefined;
  let gone = false;

  const beginning = useAction(async () => {
    state.value = 'asking';
    try {
      speaking = await store.listen!();
    } catch (e) {
      state.value = 'off';
      throw e;
    }
    if (gone) return drop();
    state.value = 'listening';
    seconds.value = 0;
    timer = setInterval(() => {
      seconds.value++;
      if (seconds.value >= longest) void ending.run();
    }, 1000);
  }, { failed: t('The microphone could not be used.') });

  const ending = useAction(async () => {
    clearInterval(timer);
    state.value = 'writing';
    try {
      const text = await speaking!.text();
      if (!gone) put(text);
    } finally {
      speaking = null;
      state.value = 'off';
    }
  }, { failed: t('The dictation could not be transcribed.') });

  /** Gives up, without a text. */
  function drop() {
    clearInterval(timer);
    speaking?.drop();
    speaking = null;
    state.value = 'off';
  }

  function press() {
    if (state.value === 'off') void beginning.run();
    else if (state.value === 'listening') void ending.run();
  }

  onScopeDispose(() => {
    gone = true;
    if (state.value === 'listening') drop();
  });
  return { state, seconds, press, drop };
}
