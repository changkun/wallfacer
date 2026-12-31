// What is pulled over the screen with the mouse, a pen or a finger: the edge of a pane, a
// window, a panel. An edge also moves with the arrow keys; see PaneEdge.vue.
import { onScopeDispose, readonly, ref, type Ref } from 'vue';
import { escapePutsBack } from './layers';

interface Pulled {
  /** A press that trembles is still a press: nothing moves before the pointer is so many pixels away. */
  slack?: number;
  /** How far the pointer is from where it went down, and the event that says so. */
  move: (dx: number, dy: number, at: PointerEvent) => void;
  /** It was let go, or taken away by the browser, which is no choice of the person. */
  end?: (canceled: boolean) => void;
  /** Escape ends it as well, as canceled. Without it the key goes to the page. */
  escapes?: boolean;
}

/** One thing is pulled at a time. It is let go when the component is gone. */
export function usePull() {
  let stop = () => {};
  onScopeDispose(() => stop());

  return (start: PointerEvent, { move, end, slack = 0, escapes }: Pulled) => {
    if (start.button) return;
    start.preventDefault();
    stop();
    // Over a frame, its page would get the events otherwise.
    (start.target as Element).setPointerCapture?.(start.pointerId);
    const listening = new AbortController();
    stop = () => listening.abort();
    const give = (canceled: boolean) => { stop(); end?.(canceled); };
    if (escapes) listening.signal.addEventListener('abort', escapePutsBack(() => give(true)));
    let moves = !slack;
    const on = (name: 'pointermove' | 'pointerup' | 'pointercancel', does: (e: PointerEvent) => void) =>
      window.addEventListener(name, (e) => { if (e.pointerId === start.pointerId) does(e); }, { signal: listening.signal });
    on('pointermove', (e) => {
      const [dx, dy] = [e.clientX - start.clientX, e.clientY - start.clientY];
      moves ||= Math.hypot(dx, dy) >= slack;
      if (moves) move(dx, dy, e);
    });
    on('pointerup', () => give(false));
    on('pointercancel', () => give(true));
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
  /** Gives the pane the size that it has without a choice. */
  reset: () => void;
  /** The pointer moves it now. */
  pulled: Readonly<Ref<boolean>>;
}

const STEP = 20;

interface EdgeOf extends Pick<Edge, 'size' | 'least' | 'most' | 'upright' | 'reset'> {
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
  const pulled = ref(false);
  return {
    ...edge,
    pulled: readonly(pulled),
    pull(start) {
      const from = edge.size.value;
      pull(start, {
        move(dx, dy) {
          const by = edge.upright ? dx : dy;
          // A press alone chooses nothing.
          if (!by && !pulled.value) return;
          pulled.value = true;
          resize(from + grows * by);
        },
        end() {
          if (pulled.value) done?.();
          pulled.value = false;
        },
      });
    },
    step(by) {
      resize(edge.size.value + grows * by * STEP);
      done?.();
    },
  };
}
