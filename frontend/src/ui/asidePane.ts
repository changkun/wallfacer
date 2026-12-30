// A pane at the right of a page that goes from the top of the window to its foot, with a head of
// its own beside the bar. The bar is over the page only, and ends where the pane begins. With
// a panel docked at the right of the page or above it there is no such place, and the pane
// stands below the bar as the page does.
import { ref, type Directive } from 'vue';

/** In pixels from the right edge of the page, and 0 while no pane reaches to the top. */
export const asideWidth = ref(0);

const watched = new WeakMap<HTMLElement, ResizeObserver>();
const hidden = new WeakMap<HTMLElement, boolean>();

function measure(el: HTMLElement) {
  const { width, right } = el.getBoundingClientRect();
  const page = el.closest('.dock-ws');
  const isFree = !!page && !hidden.get(el) && !page.querySelector(':scope > .dock-region--top') && Math.abs(page.getBoundingClientRect().right - right) < 1;
  asideWidth.value = isFree ? Math.round(width) : 0;
}

/**
 * For the element of the pane, which leaves the room of `--under-bar` free while it stands below the bar. With
 * false its page is below another one, whose bar goes over all of the window.
 */
export const vAside: Directive<HTMLElement, boolean | undefined> = {
  mounted(el, { value }) {
    hidden.set(el, value === false);
    if (typeof ResizeObserver !== 'undefined') {
      const observer = new ResizeObserver(() => { measure(el); });
      watched.set(el, observer);
      // The page changes its size when a panel is docked, and the pane mostly does not.
      for (const it of [el, el.parentElement]) if (it) observer.observe(it);
    }
    measure(el);
  },
  updated(el, { value }) {
    hidden.set(el, value === false);
    measure(el);
  },
  beforeUnmount(el) {
    watched.get(el)?.disconnect();
    asideWidth.value = 0;
  },
};
