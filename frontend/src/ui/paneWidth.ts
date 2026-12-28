// The width of a list beside a page: dragged or moved with the arrow keys at its edge
// (PaneEdge.vue), and remembered. Drawn very narrow, the list folds away.
import { onScopeDispose, ref, type Ref } from 'vue';
import { getStored, setStored } from '../lib/storage';

export const LEAST = 200;
export const MOST = 520;
const FOLDS_AT = 150;
const STEP = 20;

const fit = (width: number) => Math.min(MOST, Math.max(LEAST, Math.round(width)));

export interface PaneWidth {
  width: Ref<number>;
  folded: Ref<boolean>;
  fold: (on: boolean) => void;
  step: (by: 1 | -1) => void;
  drag: (start: PointerEvent) => void;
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
    width.value = fit(to);
    setStored(kept.width, String(width.value));
  }

  let stop = () => {};
  function drag(start: PointerEvent) {
    start.preventDefault();
    const from = width.value - start.clientX;
    const move = (e: PointerEvent) => {
      const wanted = from + e.clientX;
      if (wanted >= FOLDS_AT) {
        resize(wanted);
        return;
      }
      stop();
      fold(true);
    };
    stop = () => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', stop);
      window.removeEventListener('pointercancel', stop);
    };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', stop);
    window.addEventListener('pointercancel', stop);
  }
  onScopeDispose(() => stop());

  return { width, folded, fold, step: (by) => resize(width.value + by * STEP), drag };
}
