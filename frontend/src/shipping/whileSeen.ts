// What happens on GitHub reaches this page only when it asks. It asks while
// somebody looks at it, and at once when they come back.
import { onMounted, onScopeDispose } from 'vue';

const EVERY_MS = 30_000;

export function useWhileSeen(reload: () => unknown, every = EVERY_MS) {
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
  onMounted(() => { follow(); document.addEventListener('visibilitychange', seen); });
  onScopeDispose(() => { clearInterval(timer); document.removeEventListener('visibilitychange', seen); });
}
