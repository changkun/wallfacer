// A pane at the right of a page that goes from the top of the window to its foot, with a head of
// its own beside the bar. The bar is over the page only, and ends where the pane begins. With
// a panel docked at the right of the page or above it there is no such place, and the pane
// stands below the bar as the page does. A panel that floats over the page, as an open task does,
// is such a pane too, and can lie over another one.
import { computed, ref, shallowReactive, shallowRef, type Directive } from 'vue';
import type { Edge } from './pull';

const widths = shallowReactive(new Map<HTMLElement, number>());
/** In pixels from the right edge of the page, and 0 while no pane reaches to the top. */
export const asideWidth = computed(() => Math.max(0, ...widths.values()));

/** How much of the page a panel that floats over it covers at the right, in pixels. What scrolls in the page has as much room at its end, as `--panel-room`. */
export const panelRoom = ref(0);
/** Where it begins, in pixels of the window, for what floats over the page as well. */
export const panelLeft = ref(0);
/** Its edge at the left. The bar is above it in depth, and gives way to it beside the panel. */
export const panelEdge = shallowRef<Edge>();

const watched = new WeakMap<HTMLElement, ResizeObserver>();
const hidden = new WeakMap<HTMLElement, boolean>();

function measure(el: HTMLElement) {
  const page = el.closest('.dock-ws');
  const parent = el.parentElement;
  const isFree = !!page && !!parent && !hidden.get(el) && !page.querySelector(':scope > .dock-region--top')
    && Math.abs(page.getBoundingClientRect().right - parent.getBoundingClientRect().right) < 1;
  // Not from where it is seen, which is on its way while it comes in.
  widths.set(el, isFree ? parent.clientWidth - el.offsetLeft : 0);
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
    widths.delete(el);
  },
};
