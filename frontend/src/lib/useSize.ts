// The size of an element without its border, as far as the browser says it, and
// whether a condition on the window holds, both as they change.
import { onScopeDispose, reactive, ref, watch, type Ref } from 'vue';

export function useSize(el: Ref<HTMLElement | null>): { width: number; height: number } {
  const size = reactive({ width: 0, height: 0 });
  const measure = () => Object.assign(size, { width: el.value?.clientWidth ?? 0, height: el.value?.clientHeight ?? 0 });
  // It can come later than what it stands in, and go before.
  watch(el, (now, _, onCleanup) => {
    if (!now) return;
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    const observer = new ResizeObserver(measure);
    observer.observe(now);
    onCleanup(() => observer.disconnect());
  }, { flush: 'post', immediate: true });
  return size;
}

/** A phone, and a window as narrow: the pages are in a bar at its foot, and a control is as high as a finger needs. */
export const PHONE = '(max-width: 860px)';
/** No room for a list and what is open in it beside each other. They take turns. */
export const NARROW = '(max-width: 900px)';
/** No room for a text and a pane beside it. */
export const ONE_PANE = '(max-width: 1100px)';

/** For what the script has to know of the window; what only looks different is a media query of the style. */
export function useMedia(condition: string): Ref<boolean> {
  const query = typeof window.matchMedia === 'function' ? window.matchMedia(condition) : null;
  const holds = ref(!!query?.matches);
  const onChange = () => { holds.value = !!query?.matches; };
  query?.addEventListener('change', onChange);
  onScopeDispose(() => query?.removeEventListener('change', onChange));
  return holds;
}
