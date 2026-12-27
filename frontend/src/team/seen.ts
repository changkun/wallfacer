// Which messages about the tasks of others this browser has shown. The server keeps none
// of them, so it does not know either.
import { defineStore } from 'pinia';
import { ref } from 'vue';
import type { SharedRemark, SharedTask } from '../api/types';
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

  /** The messages that are new to a person. Their own never are. */
  function unseen(task: Pick<SharedTask, 'id' | 'remarks'>, isOwn: (r: SharedRemark) => boolean): SharedRemark[] {
    const until = instant(last.value[task.id]);
    return task.remarks.filter((r) => !isOwn(r) && !(instant(r.sent) <= until));
  }
  function see({ id, remarks }: Pick<SharedTask, 'id' | 'remarks'>) {
    const sent = remarks.at(-1)?.sent;
    if (!sent || last.value[id] === sent) return;
    last.value = { ...last.value, [id]: sent };
    setStored(KEY, JSON.stringify(last.value));
  }
  return { unseen, see };
});
