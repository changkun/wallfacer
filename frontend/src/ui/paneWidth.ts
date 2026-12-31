// The width of a list beside a page: pulled or moved with the arrow keys at its edge
// (PaneEdge.vue), and remembered. Pulled very narrow, the list folds away.
import { ref, type Ref } from 'vue';
import { getStored, setStored } from '../lib/storage';
import { useEdge, type Edge } from './pull';

const LEAST = 200;
const MOST = 520;
const FOLDS_AT = 150;

const fit = (width: number) => Math.min(MOST, Math.max(LEAST, Math.round(width)));

export interface PaneWidth {
  width: Ref<number>;
  folded: Ref<boolean>;
  fold: (on: boolean) => void;
  edge: Edge;
}

/** kept names what the browser remembers it by: the width, and whether the list is folded. */
export function usePaneWidth(kept: { width: string; folded: string }, usual = 260): PaneWidth {
  const width = ref(fit(Number(getStored(kept.width)) || usual));
  const folded = ref(getStored(kept.folded) === '1');

  function fold(on: boolean) {
    folded.value = on;
    setStored(kept.folded, on ? '1' : '0');
  }
  function resize(to: number) {
    // The pointer that has folded it may still be down.
    if (folded.value) return;
    if (to < FOLDS_AT) {
      fold(true);
      return;
    }
    width.value = fit(to);
    setStored(kept.width, String(width.value));
  }

  return { width, folded, fold, edge: useEdge({ size: width, least: LEAST, most: () => MOST, upright: true, resize, reset: () => resize(usual) }) };
}
