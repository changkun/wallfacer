// The width of the list beside the page: dragged or moved with the arrow keys,
// and remembered. Drawn very narrow, the list folds away.
import { ref } from 'vue';
import { getStored, setStored } from '../lib/storage';

const WIDTH_KEY = 'wallfacer-spec-sidebar-width';
const FOLDED_KEY = 'wallfacer-spec-tree-collapsed';
export const MIN = 200;
export const MAX = 520;
const FOLD_AT = 150;

const clamp = (width: number) => Math.min(MAX, Math.max(MIN, width));

export function usePaneWidth() {
  const width = ref(clamp(Number(getStored(WIDTH_KEY)) || 280));
  const folded = ref(getStored(FOLDED_KEY) === '1');

  function fold(on: boolean) {
    folded.value = on;
    setStored(FOLDED_KEY, on ? '1' : '0');
  }
  function resize(to: number) {
    width.value = clamp(to);
    setStored(WIDTH_KEY, String(width.value));
  }

  function drag(start: PointerEvent) {
    start.preventDefault();
    const from = width.value - start.clientX;
    const move = (e: PointerEvent) => {
      const wanted = from + e.clientX;
      if (wanted < FOLD_AT) {
        stop();
        fold(true);
      } else {
        resize(wanted);
      }
    };
    const stop = () => {
      document.removeEventListener('pointermove', move);
      document.removeEventListener('pointerup', stop);
      document.removeEventListener('pointercancel', stop);
    };
    document.addEventListener('pointermove', move);
    document.addEventListener('pointerup', stop);
    document.addEventListener('pointercancel', stop);
  }

  return { width, folded, fold, resize, drag };
}
