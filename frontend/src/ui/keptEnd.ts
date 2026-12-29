// A foot that lies over the end of a pane, such as the field for a message. When it
// grows, it would cover what somebody reads there.
import { onBeforeUnmount, watch, type Ref } from 'vue';

/** Browsers round what is left to scroll. */
const ROUNDED = 4;

/** Keeps a pane at its end while its foot grows. Anywhere else, nothing in it moves. */
export function useKeptEnd(foot: Ref<HTMLElement | null>, panes: () => (HTMLElement | null)[]) {
  let sizes: ResizeObserver | undefined;
  watch(foot, (el) => {
    sizes?.disconnect();
    if (!el || typeof ResizeObserver === 'undefined') return;
    let height = el.offsetHeight;
    sizes = new ResizeObserver(() => {
      const grown = el.offsetHeight - height;
      height += grown;
      if (grown <= 0) return;
      for (const pane of panes()) {
        if (pane && pane.scrollHeight - grown - pane.scrollTop - pane.clientHeight < ROUNDED) pane.scrollTop = pane.scrollHeight;
      }
    });
    sizes.observe(el);
  }, { flush: 'post', immediate: true });
  onBeforeUnmount(() => sizes?.disconnect());
}
