// Whether the keyboard of a phone is on the screen.
import { onScopeDispose, ref, type Ref } from 'vue';

// A browser that hides its own bars changes the height by less.
const KEYBOARD = 150;

/** The keyboard lies over the page, which keeps its height; only the part that is seen gets lower. */
export function useKeyboardUp(): Ref<boolean> {
  const up = ref(false);
  const { visualViewport: seen } = window;
  const measure = () => { up.value = !!seen && seen.height * seen.scale < document.documentElement.clientHeight - KEYBOARD; };
  measure();
  seen?.addEventListener('resize', measure);
  onScopeDispose(() => seen?.removeEventListener('resize', measure));
  return up;
}
