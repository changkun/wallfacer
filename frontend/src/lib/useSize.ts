// The size of an element without its border, as far as the browser says it, and
// whether a condition on the window holds, both as they change.
import { onBeforeUnmount, onMounted, reactive, ref, type Ref } from 'vue';

export function useSize(el: Ref<HTMLElement | null>): { width: number; height: number } {
  const size = reactive({ width: 0, height: 0 });
  const measure = () => Object.assign(size, { width: el.value?.clientWidth ?? 0, height: el.value?.clientHeight ?? 0 });
  let observer: ResizeObserver | undefined;
  onMounted(() => {
    if (!el.value) return;
    measure();
    if (typeof ResizeObserver === 'undefined') return;
    observer = new ResizeObserver(measure);
    observer.observe(el.value);
  });
  onBeforeUnmount(() => observer?.disconnect());
  return size;
}

/** For what the script has to know of the window; what only looks different is a media query of the style. */
export function useMedia(condition: string): Ref<boolean> {
  const query = typeof window.matchMedia === 'function' ? window.matchMedia(condition) : null;
  const holds = ref(!!query?.matches);
  const onChange = () => { holds.value = !!query?.matches; };
  query?.addEventListener('change', onChange);
  onBeforeUnmount(() => query?.removeEventListener('change', onChange));
  return holds;
}
