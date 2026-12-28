// The part of something large that is in sight. One of its points is drawn at x * scale + view.x.

export interface Point { x: number; y: number }
export interface Size { width: number; height: number }
export interface View extends Point { scale: number }
/** What is kept free around the points. */
export interface Margin { side: number; top: number; bottom: number }

const SMALLEST = 0.12;
export const LARGEST = 3;

export const clamp = (n: number, low: number, high: number) => Math.min(high, Math.max(low, n));

/** Everything in sight and in the middle, not larger than `most`. */
export function fit(points: Iterable<Point>, area: Size, margin: Margin, most = 1): View {
  const all = [...points];
  if (!all.length) return { x: 0, y: 0, scale: 1 };
  const [left, right] = [Math.min(...all.map((p) => p.x)), Math.max(...all.map((p) => p.x))];
  const [top, bottom] = [Math.min(...all.map((p) => p.y)), Math.max(...all.map((p) => p.y))];
  const room = { width: area.width - 2 * margin.side, height: area.height - margin.top - margin.bottom };
  const scale = Math.min(most, Math.max(1, room.width) / (right - left || 1), Math.max(1, room.height) / (bottom - top || 1));
  return {
    scale,
    x: area.width / 2 - ((left + right) / 2) * scale,
    y: margin.top + room.height / 2 - ((top + bottom) / 2) * scale,
  };
}

/** Larger or smaller, with the point of the screen staying where it is. */
export function zoom(view: View, by: number, around: Point): View {
  // Something very large may be in sight as a whole below the smallest scale.
  const scale = clamp(view.scale * by, Math.min(SMALLEST, view.scale), LARGEST);
  const k = scale / view.scale;
  return { scale, x: around.x - (around.x - view.x) * k, y: around.y - (around.y - view.y) * k };
}
