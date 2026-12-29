// Which bar of a chart its numbers are shown for: the one under the pointer, or the one that
// the arrow keys have reached.
import { computed, ref, type Ref } from 'vue';

export function useBar<T>(bars: Ref<T[]>) {
  const at = ref<number | null>(null);
  const shown = computed(() => (at.value === null ? undefined : bars.value[at.value]));
  /** Where the middle of the bar is, in percent of the width. */
  const middle = computed(() => (((at.value ?? 0) + 0.5) / bars.value.length) * 100);
  function onKey(e: KeyboardEvent) {
    const last = bars.value.length - 1;
    const from = at.value ?? last;
    const to = { ArrowLeft: Math.max(0, from - 1), ArrowRight: Math.min(last, from + 1), Home: 0, End: last }[e.key];
    if (to === undefined) return;
    e.preventDefault();
    at.value = to;
  }
  return { at, shown, middle, onKey };
}
