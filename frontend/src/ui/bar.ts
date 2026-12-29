// The one bar over a page. The frame of the console draws it and names the page in it. What
// the page has as its head goes into two places there, through InBar: beside the name what is
// open, and at the right the tools.
import { computed, onScopeDispose, ref, shallowRef, watchEffect } from 'vue';

export type Place = 'beside' | 'tools';

/** Where the places are, while there is a bar. */
export const places = { beside: shallowRef<HTMLElement | null>(null), tools: shallowRef<HTMLElement | null>(null) };

/** The width of the bar in pixels, and 0 while it is not known. */
export const barWidth = ref(0);
const TIGHT = 560;
/** The bar has room for the controls of a page and not for their words, as on a phone. */
export const barIsTight = computed(() => barWidth.value > 0 && barWidth.value < TIGHT);

/** The name of the page, as the bar has it. */
export const nameInBar = ref('');

const headings = ref(0);
/** The page has a heading of its own, so the name in the bar is none. */
export const pageHasHeading = computed(() => headings.value > 0);

/** Says that a part of the page is its heading while has() is true. */
export function usePageHeading(has: () => boolean) {
  let counted = false;
  const count = (now: boolean) => {
    if (now !== counted) headings.value += now ? 1 : -1;
    counted = now;
  };
  watchEffect(() => count(has()));
  onScopeDispose(() => count(false));
}
