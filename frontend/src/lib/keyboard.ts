// The keyboard of a phone. It lies over the page, which keeps its height; only the part that is
// seen gets lower.
import { onScopeDispose, ref } from 'vue';

// A browser that hides its own bars changes the height by less.
const KEYBOARD = 150;

/** Whether it is on the screen, and how many pixels of the page it covers at the end. */
export function useKeyboard() {
  const up = ref(false);
  const covers = ref(0);
  const { visualViewport: seen } = window;
  function measure() {
    const all = document.documentElement.clientHeight;
    up.value = !!seen && seen.height * seen.scale < all - KEYBOARD;
    covers.value = seen && up.value ? Math.max(0, Math.round(all - seen.offsetTop - seen.height)) : 0;
  }
  measure();
  // The browser moves the page under the keyboard as well, to show the field.
  for (const type of ['resize', 'scroll']) seen?.addEventListener(type, measure);
  onScopeDispose(() => { for (const type of ['resize', 'scroll']) seen?.removeEventListener(type, measure); });
  return { up, covers };
}
