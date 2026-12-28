// Where the nodes of the graph go. Work flows from left to right: a node is in
// a later layer than everything it waits for or is a part of. A layer with many
// nodes is folded into several columns, as many as fit the shape of the area
// the graph is shown in, and the nodes are spread over that area.
import type { GraphEdge, GraphNode } from '../../api/types';
import type { Point, Size } from '../../ui/view';

/** The room for a node with its name, at full size. */
const CELL = { width: 112, height: 66 };
const BETWEEN_LAYERS = 36;
/** How far the nodes are drawn apart where there is room to spare. */
const MOST_SPREAD = 1.8;

/** The nodes in the order of the work, and apart from them those that nothing depends on. */
export function layersOf(nodes: Pick<GraphNode, 'id'>[], edges: Pick<GraphEdge, 'from' | 'to'>[]): { layers: string[][]; alone: string[] } {
  const before = new Map(nodes.map((n) => [n.id, [] as string[]]));
  const linked = new Set<string>();
  for (const { from, to } of edges) {
    if (!before.has(from) || !before.has(to) || from === to) continue;
    before.get(to)!.push(from);
    linked.add(from).add(to);
  }
  const depth = new Map<string, number>();
  const open = new Set<string>();
  const depthOf = (id: string): number => {
    const known = depth.get(id);
    if (known !== undefined) return known;
    if (open.has(id)) return 0; // specs that wait for each other in a circle
    open.add(id);
    const d = Math.max(-1, ...before.get(id)!.map(depthOf)) + 1;
    open.delete(id);
    depth.set(id, d);
    return d;
  };

  const layers: string[][] = [];
  for (const { id } of nodes) if (linked.has(id)) (layers[depthOf(id)] ??= []).push(id);
  const full = layers.filter(Boolean);
  // A node goes near the ones it comes from, so that fewer lines cross.
  const place = new Map<string, number>();
  for (const layer of full) {
    const wish = (id: string) => {
      const at = before.get(id)!.map((p) => place.get(p)).filter((p) => p !== undefined);
      return at.length ? at.reduce((a, b) => a + b, 0) / at.length : 0.5;
    };
    const order = new Map(layer.map((id) => [id, wish(id)]));
    layer.sort((a, b) => order.get(a)! - order.get(b)!);
    layer.forEach((id, i) => place.set(id, (i + 0.5) / layer.length));
  }
  return { layers: full, alone: nodes.filter((n) => !linked.has(n.id)).map((n) => n.id) };
}

/** Layers from left to right, each folded into columns of so many rows. */
function columnsOf(layers: string[][], rows: number): { at: Map<string, Point> } & Size {
  const at = new Map<string, Point>();
  const height = Math.min(rows, Math.max(...layers.map((layer) => layer.length))) * CELL.height;
  let x = 0;
  for (const layer of layers) {
    layer.forEach((id, i) => {
      const column = Math.floor(i / rows);
      const inColumn = Math.min(rows, layer.length - column * rows);
      at.set(id, { x: x + column * CELL.width, y: (height - inColumn * CELL.height) / 2 + (i % rows) * CELL.height });
    });
    x += Math.ceil(layer.length / rows) * CELL.width + BETWEEN_LAYERS;
  }
  return { at, width: x - BETWEEN_LAYERS, height };
}

/** The same with the nodes that stand alone in rows under it, for an area that is high rather than wide. */
function withRowsBelow(layers: string[][], alone: string[], rows: number): ReturnType<typeof columnsOf> {
  const flow = columnsOf(layers, rows);
  const columns = Math.max(1, Math.round(flow.width / CELL.width));
  const step = flow.width / columns;
  const top = flow.height + BETWEEN_LAYERS;
  alone.forEach((id, i) => flow.at.set(id, { x: (i % columns) * step, y: top + Math.floor(i / columns) * CELL.height }));
  return { ...flow, height: top + Math.ceil(alone.length / columns) * CELL.height };
}

export function layout(nodes: Pick<GraphNode, 'id'>[], edges: Pick<GraphEdge, 'from' | 'to'>[], area: Size): Map<string, Point> {
  const { layers, alone } = layersOf(nodes, edges);
  const all = alone.length ? [...layers, alone] : layers;
  if (!all.length) return new Map();

  const scaleOf = (size: Size) => Math.min(area.width / size.width, area.height / size.height);
  const most = Math.max(...all.map((layer) => layer.length));
  let best = columnsOf(all, 1);
  for (let rows = 1; rows <= most; rows++) {
    const tries = [columnsOf(all, rows)];
    if (layers.length && alone.length) tries.push(withRowsBelow(layers, alone, rows));
    for (const made of tries) if (scaleOf(made) > scaleOf(best)) best = made;
  }

  const scale = Math.min(1, scaleOf(best));
  const spread = (room: number, used: number) => Math.min(MOST_SPREAD, Math.max(1, room / scale / used));
  const [wide, high] = [spread(area.width, best.width), spread(area.height, best.height)];
  return new Map([...best.at].map(([id, { x, y }]) => [id, { x: x * wide, y: y * high }]));
}
