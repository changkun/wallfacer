// The part of the graph that is in sight. A point of the graph is drawn at
// x * scale + view.x; names and marks keep their size on the screen.

export interface Point { x: number; y: number }
export interface Size { width: number; height: number }
export interface View extends Point { scale: number }

const SMALLEST = 0.12;
export const LARGEST = 3;
/** What is kept free around the nodes: half a name to each side, the name below, the buttons above. */
export const MARGIN = { side: 52, top: 60, bottom: 44 };

const clamp = (n: number, low: number, high: number) => Math.min(high, Math.max(low, n));

/** Everything in sight and in the middle, not larger than full size. */
export function fit(points: Iterable<Point>, area: Size): View {
  const all = [...points];
  if (!all.length) return { x: 0, y: 0, scale: 1 };
  const [left, right] = [Math.min(...all.map((p) => p.x)), Math.max(...all.map((p) => p.x))];
  const [top, bottom] = [Math.min(...all.map((p) => p.y)), Math.max(...all.map((p) => p.y))];
  const room = { width: area.width - 2 * MARGIN.side, height: area.height - MARGIN.top - MARGIN.bottom };
  const scale = Math.min(1, Math.max(1, room.width) / (right - left || 1), Math.max(1, room.height) / (bottom - top || 1));
  return {
    scale,
    x: area.width / 2 - ((left + right) / 2) * scale,
    y: MARGIN.top + room.height / 2 - ((top + bottom) / 2) * scale,
  };
}

/** Larger or smaller, with the point of the screen staying where it is. */
export function zoom(view: View, by: number, around: Point): View {
  // A very large graph may be in sight as a whole below the smallest scale.
  const scale = clamp(view.scale * by, Math.min(SMALLEST, view.scale), LARGEST);
  const k = scale / view.scale;
  return { scale, x: around.x - (around.x - view.x) * k, y: around.y - (around.y - view.y) * k };
}

/** Moved as little as brings a point of the graph into sight with its name. */
export function reveal(view: View, point: Point, area: Size): View {
  const at = { x: point.x * view.scale + view.x, y: point.y * view.scale + view.y };
  return {
    ...view,
    x: view.x + clamp(at.x, MARGIN.side, Math.max(MARGIN.side, area.width - MARGIN.side)) - at.x,
    y: view.y + clamp(at.y, MARGIN.top, Math.max(MARGIN.top, area.height - MARGIN.bottom)) - at.y,
  };
}

/** The next node in the direction of an arrow key: near, and rather straight ahead than aside. */
export function neighbour(at: ReadonlyMap<string, Point>, from: string, key: string): string | null {
  const here = at.get(from);
  const way = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[key];
  if (!here || !way) return null;
  let found: string | null = null;
  let least = Infinity;
  for (const [id, p] of at) {
    const ahead = (p.x - here.x) * way[0] + (p.y - here.y) * way[1];
    const aside = Math.abs((p.x - here.x) * way[1]) + Math.abs((p.y - here.y) * way[0]);
    if (id === from || ahead <= 0 || aside > ahead * 2) continue;
    if (ahead + aside * 2 < least) [found, least] = [id, ahead + aside * 2];
  }
  return found;
}
