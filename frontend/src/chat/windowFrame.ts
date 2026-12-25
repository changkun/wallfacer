// Where the chat window stands and how large it is: moved by its header,
// resized by any edge or corner, remembered between visits, and always
// reachable, however small the browser's window becomes.
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue';
import { getStored, setStored } from '../lib/storage';

const KEY = 'wallfacer-chat-window-frame';
const MARGIN = 16;
const MIN = { w: 300, h: 320 };
/** This much of the window stays inside the browser's, so that it can be pulled back. */
const REACHABLE = 48;

export interface Frame { x: number; y: number; w: number; h: number }
/** Below this width of the browser's window there is no room to move it in: it takes the width. */
const NARROW = 640;
const SIDE = 8;

/** The edges a drag moves; none of them means that the whole window moves. */
export type Edges = '' | 'n' | 's' | 'e' | 'w' | 'ne' | 'nw' | 'se' | 'sw';

const between = (v: number, low: number, high: number) => Math.min(Math.max(v, low), Math.max(low, high));

export function fit(f: Frame, room: { w: number; h: number }): Frame {
  const w = between(f.w, Math.min(MIN.w, room.w), room.w);
  const h = between(f.h, Math.min(MIN.h, room.h), room.h);
  return {
    w, h,
    x: between(f.x, REACHABLE - w, room.w - REACHABLE),
    // The header is on top: it may never be above the browser's window.
    y: between(f.y, 0, room.h - REACHABLE),
  };
}

export function dragged(from: Frame, edges: Edges, dx: number, dy: number, room: { w: number; h: number }): Frame {
  if (!edges) return fit({ ...from, x: from.x + dx, y: from.y + dy }, room);
  const f = { ...from };
  if (edges.includes('e')) f.w = between(from.w + dx, MIN.w, room.w - from.x);
  if (edges.includes('s')) f.h = between(from.h + dy, MIN.h, room.h - from.y);
  // The opposite edge stands still.
  if (edges.includes('w')) { f.w = between(from.w - dx, MIN.w, from.x + from.w); f.x = from.x + from.w - f.w; }
  if (edges.includes('n')) { f.h = between(from.h - dy, MIN.h, from.y + from.h); f.y = from.y + from.h - f.h; }
  return f;
}

const room = () => ({ w: window.innerWidth, h: window.innerHeight });

function stored(): Frame {
  const { w, h } = room();
  const start: Frame = { w: 380, h: 520, x: w - 380 - MARGIN, y: h - 520 - MARGIN };
  try {
    return { ...start, ...JSON.parse(getStored(KEY) ?? '{}') };
  } catch {
    return start;
  }
}

/** The frame on a small screen: the full width, and the lower part of the height. */
export function narrowFrame(at: { w: number; h: number }): Frame {
  const h = Math.min(at.h - 72, Math.max(MIN.h, Math.round(at.h * 0.85)));
  return { x: SIDE, y: at.h - h - SIDE, w: at.w - 2 * SIDE, h };
}

export function useWindowFrame() {
  // What the person has chosen is kept while the browser's window is too small for it.
  const frame = reactive(stored());
  const space = ref(room());
  const movable = computed(() => space.value.w >= NARROW);
  const shown = computed(() => (movable.value ? fit(frame, space.value) : narrowFrame(space.value)));
  let end: (() => void) | null = null;

  function drag(e: PointerEvent, edges: Edges) {
    if (!movable.value) return;
    e.preventDefault();
    const from = { ...shown.value };
    const [px, py] = [e.clientX, e.clientY];
    const move = (ev: PointerEvent) =>
      Object.assign(frame, dragged(from, edges, ev.clientX - px, ev.clientY - py, room()));
    end = () => {
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', stop);
      window.removeEventListener('pointercancel', stop);
      end = null;
    };
    const stop = () => { end?.(); setStored(KEY, JSON.stringify(frame)); };
    window.addEventListener('pointermove', move);
    window.addEventListener('pointerup', stop);
    window.addEventListener('pointercancel', stop);
  }

  const measure = () => { space.value = room(); };
  onMounted(() => window.addEventListener('resize', measure));
  onBeforeUnmount(() => { window.removeEventListener('resize', measure); end?.(); });

  const style = computed(() => {
    const { x, y, w, h } = shown.value;
    return { left: `${x}px`, top: `${y}px`, width: `${w}px`, height: `${h}px` };
  });
  return { style, drag, movable };
}
