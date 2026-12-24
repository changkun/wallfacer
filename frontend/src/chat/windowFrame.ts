// Where the chat window stands and how large it is: moved by its header,
// resized by any edge or corner, remembered between visits, and always
// reachable, however small the browser's window becomes.
import { computed, onBeforeUnmount, onMounted, reactive } from 'vue';
import { getStored, setStored } from '../lib/storage';

const KEY = 'wallfacer-chat-window-frame';
const MARGIN = 16;
const MIN = { w: 300, h: 320 };
/** This much of the window stays inside the browser's, so that it can be pulled back. */
const REACHABLE = 48;

export interface Frame { x: number; y: number; w: number; h: number }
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
    return fit({ ...start, ...JSON.parse(getStored(KEY) ?? '{}') }, room());
  } catch {
    return fit(start, room());
  }
}

export function useWindowFrame() {
  const frame = reactive(stored());
  let end: (() => void) | null = null;

  function drag(e: PointerEvent, edges: Edges) {
    e.preventDefault();
    const from = { ...frame };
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

  const refit = () => Object.assign(frame, fit(frame, room()));
  onMounted(() => window.addEventListener('resize', refit));
  onBeforeUnmount(() => { window.removeEventListener('resize', refit); end?.(); });

  const style = computed(() => ({
    left: `${frame.x}px`, top: `${frame.y}px`, width: `${frame.w}px`, height: `${frame.h}px`,
  }));
  return { style, drag };
}
