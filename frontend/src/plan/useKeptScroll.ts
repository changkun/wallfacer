// Remembers how far down the page was read, for each step of the history. The
// browser does this only for the window, and the plan scrolls in a pane.
import { nextTick, onBeforeUnmount, onMounted, type Ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';

type Step = { position?: number; planScroll?: number } | null;
const step = () => window.history.state as Step;

/** For the text of a page, once it is there: goes to where it was left, or to the heading in the address. */
export function useKeptScroll(text: Ref<HTMLElement | null>) {
  const route = useRoute();
  const router = useRouter();
  let pane: HTMLElement | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  const mine = step()?.position;

  function keep() {
    clearTimeout(timer);
    timer = undefined;
    // After Back, the state is already that of the page before.
    if (pane && step() && step()?.position === mine) window.history.replaceState({ ...step(), planScroll: pane.scrollTop }, '');
  }
  const later = () => { timer ??= setTimeout(keep, 150); };
  const stop = router.beforeEach(() => { if (timer) keep(); });

  onMounted(async () => {
    pane = text.value?.closest<HTMLElement>('[data-plan-pane]') ?? null;
    if (!pane) return;
    await nextTick();
    const kept = step()?.planScroll;
    const heading = kept === undefined && route.hash ? document.getElementById(decodeURIComponent(route.hash.slice(1))) : null;
    if (heading && text.value?.contains(heading)) heading.scrollIntoView();
    else pane.scrollTop = kept ?? 0;
    pane.addEventListener('scroll', later, { passive: true });
  });
  onBeforeUnmount(() => {
    stop();
    clearTimeout(timer);
    pane?.removeEventListener('scroll', later);
  });
}
