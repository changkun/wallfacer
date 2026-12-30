// The end of a pane in which somebody or something writes: a chat, the steps of an agent, the
// output of a program. Whoever reads the end goes along with it, and whoever has scrolled up
// stays where they are.
import { onBeforeUnmount, watch } from 'vue';

/** Browsers round what is left to scroll. */
const ROUNDED = 4;
/** Whoever scrolls down as far as this wants the end. */
const NEAR = 48;

/**
 * Follows the end of a pane until the person scrolls up. That a pane is not at its end does not
 * say so: it may have grown since it was put there, before the browser tells of the scrolling.
 */
export function useFollowedEnd(pane: () => HTMLElement | null) {
  let follows = true;
  let last = 0;
  let height = 0;

  const left = (el: HTMLElement) => el.scrollHeight - el.scrollTop - el.clientHeight;
  function onScroll() {
    const el = pane();
    if (!el) return;
    // What stands beside the pane has taken or left some of its room, so what moved is the browser's.
    const resized = el.clientHeight !== height;
    height = el.clientHeight;
    if (resized && follows) toEnd();
    else if (left(el) < ROUNDED) follows = true;
    else if (el.scrollTop < last) follows = false;
    else if (left(el) < NEAR) follows = true;
    last = el.scrollTop;
  }
  watch(pane, (el, before) => {
    before?.removeEventListener('scroll', onScroll);
    el?.addEventListener('scroll', onScroll, { passive: true });
  }, { flush: 'post', immediate: true });
  onBeforeUnmount(() => pane()?.removeEventListener('scroll', onScroll));

  /** For when something was written: goes to the end, unless the person reads further up. */
  function toEnd() {
    const el = pane();
    if (!el || !follows) return;
    el.scrollTop = el.scrollHeight;
    last = el.scrollTop;
    height = el.clientHeight;
  }
  /** Goes to the end from wherever the person is. */
  function follow() {
    follows = true;
    toEnd();
  }
  /** For a pane that was filled and not written: the person is where it is now. */
  function stay() {
    const el = pane();
    if (el) follows = left(el) < NEAR;
  }
  return { toEnd, follow, stay };
}
