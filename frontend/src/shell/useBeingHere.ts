// Tells the server that a person uses the console, so that it sends nothing to them
// elsewhere. An open page alone says nothing: it asks for much by itself.
import { onBeforeUnmount, onMounted } from 'vue';
import { call } from '../stores/call';

/** Shorter than the two minutes after which the server counts them as away. */
const AGAIN_MS = 60_000;
/** What people do and pages do not: typing is an input. */
const USES = ['pointerdown', 'pointermove', 'wheel', 'input'] as const;

export function useBeingHere() {
  let said = -Infinity;

  function use() {
    if (performance.now() - said < AGAIN_MS) return;
    said = performance.now();
    // Nobody waits for the answer. Without one the person is told in Slack as well.
    call('POST /api/notices/used').catch(() => { said = -Infinity; });
  }

  onMounted(() => { for (const kind of USES) window.addEventListener(kind, use, { passive: true, capture: true }); });
  onBeforeUnmount(() => { for (const kind of USES) window.removeEventListener(kind, use, { capture: true }); });

  /** Has the next use told at once: a notice came, and with it the person has seen it. */
  return { ask: () => { said = -Infinity; } };
}
