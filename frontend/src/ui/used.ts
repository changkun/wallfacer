// Whether somebody uses a part of a page: until the focus is elsewhere for good, as a menu or a
// list that a button of it has opened gives it back.
import { nextTick, ref } from 'vue';

/** Whoever draws the elements sets `used`, and hands over each `focusout` in them. */
export function useUsed(own: () => (HTMLElement | null | undefined)[]) {
  const used = ref(false);
  async function onFocusout(e: FocusEvent) {
    if (own().some((el) => el?.contains(e.relatedTarget as Node | null))) return;
    await nextTick();
    if (!own().some((el) => el?.querySelector('[aria-expanded="true"]'))) used.value = false;
  }
  return { used, onFocusout };
}
