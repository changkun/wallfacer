// Whether the server answers. The stream of the tasks, which every page of the
// console holds open, tells it (shell/useLiveTasks.ts); all others ask here.
import { defineStore } from 'pinia';
import { onScopeDispose, ref, watch } from 'vue';
import type { ConnState } from './useSse';

/** A short gap, as after a change of tabs, is no reason for an alarm. */
const GRACE_MS = 1000;

export const useConnection = defineStore('connection', () => {
  const state = ref<ConnState>('closed');
  /** The server has been away for longer than a moment. A bar over the page says so. */
  const offline = ref(false);
  /** How often it has come back. */
  const returns = ref(0);

  let lost = false;
  let timer: ReturnType<typeof setTimeout> | undefined;
  onScopeDispose(() => clearTimeout(timer));

  function now(is: ConnState) {
    if (is === 'ok') {
      clearTimeout(timer);
      timer = undefined;
      if (lost || offline.value) returns.value++;
      lost = false;
      offline.value = false;
    } else {
      lost ||= state.value === 'ok';
      timer ??= setTimeout(() => { offline.value = true; }, GRACE_MS);
    }
    state.value = is;
  }

  return { state, offline, returns, now };
});

/** Calls work each time the server is back, for as long as the caller is there. */
export function onReturn(work: () => void) {
  const connection = useConnection();
  watch(() => connection.returns, () => work());
}
