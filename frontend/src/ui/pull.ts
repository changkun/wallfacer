// What is pulled over the screen with the mouse, a pen or a finger: the edge of a pane, a
// window, a panel. An edge also moves with the arrow keys; see PaneEdge.vue.
import { onScopeDispose, type Ref } from 'vue';

interface Pulled {
  /** How far the pointer is from where it went down, and the event that says so. */
  move: (dx: number, dy: number, at: PointerEvent) => void;
  /** It was let go, or taken away by the browser, which is no choice of the person. */
  end?: (canceled: boolean) => void;
}

/** One thing is pulled at a time. It is let go when the component is gone. */
export function usePull() {
  let stop = () => {};
  onScopeDispose(() => stop());

  return (start: PointerEvent, { move, end }: Pulled) => {
    if (start.button) return;
    start.preventDefault();
    stop();
    // Over a frame, its page would get the events otherwise.
    (start.target as Element).setPointerCapture?.(start.pointerId);
    const listening = new AbortController();
    stop = () => listening.abort();
    const on = (name: 'pointermove' | 'pointerup' | 'pointercancel', does: (e: PointerEvent) => void) =>
      window.addEventListener(name, (e) => { if (e.pointerId === start.pointerId) does(e); }, { signal: listening.signal });
    on('pointermove', (e) => move(e.clientX - start.clientX, e.clientY - start.clientY, e));
    on('pointerup', () => { stop(); end?.(false); });
    on('pointercancel', () => { stop(); end?.(true); });
  };
}

/** The edge of a pane, which PaneEdge.vue draws. */
export interface Edge {
  size: Ref<number>;
  least: number;
  most: () => number;
  /** It stands between left and right, and not between above and below. */
  upright: boolean;
  pull: (start: PointerEvent) => void;
  /** Moves the edge a step to the right or down, or with -1 to the left or up. */
  step: (by: 1 | -1) => void;
}

const STEP = 20;

interface EdgeOf extends Pick<Edge, 'size' | 'least' | 'most' | 'upright'> {
  /** The pane is to the right of its edge or below it. */
  after?: boolean;
  /** The size that the person wants, which may be beyond the limits. */
  resize: (to: number) => void;
  /** They have chosen it. */
  done?: () => void;
}

export function useEdge({ after = false, resize, done, ...edge }: EdgeOf): Edge {
  const pull = usePull();
  const grows = after ? -1 : 1;
  return {
    ...edge,
    pull(start) {
      const from = edge.size.value;
      pull(start, { move: (dx, dy) => resize(from + grows * (edge.upright ? dx : dy)), end: done });
    },
    step(by) {
      resize(edge.size.value + grows * by * STEP);
      done?.();
    },
  };
}
