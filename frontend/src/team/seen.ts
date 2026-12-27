// Which messages about the tasks of others this browser has shown. The server keeps none
// of them, so it does not know either.
import { defineStore } from 'pinia';
import { ref } from 'vue';
import { instant } from '../lib/format';
import { getStored, setStored } from '../lib/storage';

const KEY = 'wallfacer-seen-messages';
const KEPT_MS = 60 * 24 * 60 * 60 * 1000;

/** By the task, when the last message that was seen had been sent. */
function stored(): Record<string, string> {
  try {
    const kept = Object.entries(JSON.parse(getStored(KEY) ?? '{}') as Record<string, string>);
    return Object.fromEntries(kept.filter(([, sent]) => instant(sent) > Date.now() - KEPT_MS));
  } catch {
    return {};
  }
}

export const useSeenRemarksStore = defineStore('seen-remarks', () => {
  const last = ref(stored());

  /** Whether a message that was sent then is new to the person. Their own never are, which the caller knows. */
  const isNew = (task: string, sent: string | undefined) => !!sent && !(instant(sent) <= instant(last.value[task]));
  function see(task: string, sent: string | undefined) {
    if (!sent || last.value[task] === sent) return;
    last.value = { ...last.value, [task]: sent };
    setStored(KEY, JSON.stringify(last.value));
  }
  return { isNew, see };
});
