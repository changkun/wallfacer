// Remembers how far down a pane was read, for each step of the history. The browser does this
// only for the window.
import { onBeforeUnmount } from 'vue';
import { useRouter } from 'vue-router';

type Step = { position?: number } & Record<string, unknown> | null;
const step = () => window.history.state as Step;
const PAUSE_MS = 150;

/** What is kept under a name in the step that the page opens in, and how to keep it for a pane from now on. */
export function useKeptScroll(name: string) {
  const router = useRouter();
  let pane: HTMLElement | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const mine = step()?.position;
  const before = step()?.[name];

  function keep() {
    clearTimeout(timer);
    timer = undefined;
    // After Back, the state is already that of the page before.
    if (pane && step() && step()?.position === mine) window.history.replaceState({ ...step(), [name]: pane.scrollTop }, '');
  }
  const later = () => { timer ??= setTimeout(keep, PAUSE_MS); };
  const stop = router.beforeEach(() => { if (timer) keep(); });
  onBeforeUnmount(() => {
    stop();
    clearTimeout(timer);
    pane?.removeEventListener('scroll', later);
  });

  return {
    /** In pixels, unless the step is new. */
    before: typeof before === 'number' ? before : undefined,
    follow(el: HTMLElement) {
      pane = el;
      el.addEventListener('scroll', later, { passive: true });
    },
  };
}
