// The part of the graph that is in sight. Names and marks keep their size on the screen.
import { clamp, type Point, type Size, type View } from '../../ui/view';

/** What is kept free around the nodes: half a name to each side, the name below, the buttons above. */
export const MARGIN = { side: 52, top: 60, bottom: 44 };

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
