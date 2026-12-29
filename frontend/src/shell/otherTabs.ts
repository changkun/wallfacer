// The tabs of this browser on one console. Each gets every notice, and the person is to see
// it once: in the tab that they look at, when there is one, and what they have seen in one
// tab goes from the others.
import { onScopeDispose } from 'vue';

const LOOKED_AT = 'wallfacer-looked-at ';
const SEEN = 'wallfacer-seen';

export const looksHere = () => document.visibilityState === 'visible' && document.hasFocus();

/** onLook is called when the person comes to this tab, and onSeen with the notices that they have seen in another. */
export function useOtherTabs({ onLook, onSeen }: { onLook: () => void; onSeen: (ids: string[]) => void }) {
  const channel = typeof BroadcastChannel === 'undefined' ? null : new BroadcastChannel(SEEN);
  if (channel) channel.onmessage = (e: MessageEvent<string[]>) => onSeen(e.data);

  // While the person looks at a tab, it holds a lock that the others can see. The browser
  // releases it with the tab, however that ends. Pages without TLS have no locks, but no
  // notifications either.
  const locks: LockManager | undefined = navigator.locks;
  const mine = LOOKED_AT + Math.random();
  let release: (() => void) | undefined;

  function look() {
    if (!looksHere()) {
      release?.();
      release = undefined;
      return;
    }
    if (!release) {
      const left = new Promise<void>((resolve) => { release = resolve; });
      void locks?.request(mine, () => left);
    }
    onLook();
  }
  // The document can still have the focus while it is told that its window has lost it.
  const lookSoon = () => { setTimeout(look); };

  look();
  window.addEventListener('focus', look);
  window.addEventListener('blur', lookSoon);
  document.addEventListener('visibilitychange', look);
  onScopeDispose(() => {
    window.removeEventListener('focus', look);
    window.removeEventListener('blur', lookSoon);
    document.removeEventListener('visibilitychange', look);
    release?.();
    channel?.close();
  });

  return {
    /** Whether the person looks at another tab of the console now. */
    async lookedAt() {
      const { held = [] } = await locks?.query() ?? {};
      return held.some(({ name }) => name?.startsWith(LOOKED_AT) && name !== mine);
    },
    /** Says to the others that the person has seen these. */
    seen: (ids: string[]) => { channel?.postMessage(ids); },
  };
}
