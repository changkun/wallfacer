// Where the list at the side of a page ends, for the bar over both: the name of the page
// stands above the list, and what is open above its own part of the page.
import { ref, type Directive } from 'vue';

/** In pixels from the left edge of the page, and 0 while there is no list. */
export const sideEnd = ref(0);

const watched = new WeakMap<HTMLElement, { observer?: ResizeObserver; stands: boolean }>();

function measure(el: HTMLElement) {
  const { width, right } = el.getBoundingClientRect();
  // A panel can be docked before it.
  const from = el.closest('.dock-ws')?.getBoundingClientRect().left ?? right - width;
  sideEnd.value = watched.get(el)?.stands && width ? Math.round(right - from) : 0;
}

/** For the element of the class "side-list". It is false while the list has the page alone. */
export const vSideList: Directive<HTMLElement, boolean | undefined> = {
  mounted(el, { value = true }) {
    const observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(() => { measure(el); });
    watched.set(el, { observer, stands: value });
    observer?.observe(el);
    if (el.parentElement) observer?.observe(el.parentElement);
    measure(el);
  },
  updated(el, { value = true }) {
    watched.get(el)!.stands = value;
    measure(el);
  },
  beforeUnmount(el) {
    watched.get(el)?.observer?.disconnect();
    sideEnd.value = 0;
  },
};
