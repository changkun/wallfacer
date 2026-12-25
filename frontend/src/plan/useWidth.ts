// The size of an element, as far as the browser says it.
import { onBeforeUnmount, onMounted, ref, type Ref } from 'vue';

export function useWidth(el: Ref<HTMLElement | null>): Ref<number> {
  const width = ref(0);
  let observer: ResizeObserver | undefined;
  onMounted(() => {
    if (!el.value) return;
    width.value = el.value.clientWidth;
    if (typeof ResizeObserver === 'undefined') return;
    observer = new ResizeObserver(() => { width.value = el.value?.clientWidth ?? 0; });
    observer.observe(el.value);
  });
  onBeforeUnmount(() => observer?.disconnect());
  return width;
}
