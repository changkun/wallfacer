// What the server does not tell of, such as what happens on GitHub, is asked again and
// again while somebody looks at the page, and at once when they come back.
import { onScopeDispose } from 'vue';

/** Goes on for as long as the component or the store that calls it. */
export function useWhileSeen(reload: () => unknown, every: number) {
  let timer: ReturnType<typeof setInterval> | undefined;
  function follow() {
    clearInterval(timer);
    timer = undefined;
    if (!document.hidden) timer = setInterval(() => { void reload(); }, every);
  }
  function seen() {
    follow();
    if (!document.hidden) void reload();
  }
  follow();
  document.addEventListener('visibilitychange', seen);
  onScopeDispose(() => { clearInterval(timer); document.removeEventListener('visibilitychange', seen); });
}
