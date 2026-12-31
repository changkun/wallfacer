// How wide the rail is, which the person can pull at its edge, and which is remembered. Folded, it has
// the width of its marks.
import { computed, ref } from 'vue';
import { getStored, removeStored, setStored } from '../lib/storage';
import { useEdge } from '../ui/pull';

const WIDTH = 'wallfacer-sidebar-width';
const LEAST = 200;
const MOST = 360;
/** That of --rail-w. */
const USUAL = 220;

const fit = (to: number) => Math.round(Math.min(MOST, Math.max(LEAST, to)));

export function useRailWidth() {
  const width = ref(fit(Number(getStored(WIDTH)) || USUAL));
  const edge = useEdge({
    size: width, least: LEAST, most: () => MOST, upright: true,
    resize: (to) => { width.value = fit(to); },
    done: () => setStored(WIDTH, String(width.value)),
    reset: () => { width.value = USUAL; removeStored(WIDTH); },
  });
  return { edge, style: computed(() => ({ '--rail-w': `${width.value}px` })) };
}
