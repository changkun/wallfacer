// Where the parts of a small drawing of a page are, in whole pixels so that their edges are
// sharp. A block is one thing of the page. Many things have lower and narrower blocks, down to
// a size that is still seen as one; what then has no room is cut off, as it is on the page.
import type { Glyph } from '../lib/labels';
import type { Picture } from '../lib/display';

export const WIDTH = 84;
export const HEIGHT = 56;
/** What is left free at the edges, but for the lower one, where the page goes on. */
const EDGE = 5;
const GAP = 2;
const [WIDE, HIGH] = [WIDTH - 2 * EDGE, HEIGHT - EDGE];

export interface Box { x: number; y: number; width: number; height: number }
/** One without a state stands for a thing that could be there. */
export interface Block extends Box { state?: Glyph }
export interface Drawing {
  /** The columns or the lanes, under the blocks. */
  grounds: Box[];
  /** The heads of groups and the names in a list. */
  words: Box[];
  blocks: Block[];
  lines: { x1: number; y1: number; x2: number; y2: number }[];
}
type State = Glyph | undefined;

/** As high as so many blocks can be, one under another in the room. */
const highFor = (count: number, room: number, most: number) => Math.max(3, Math.min(most, Math.floor(room / Math.max(1, count)) - GAP));
/** As wide as so many columns can be, side by side. */
const wideFor = (count: number) => Math.max(8, Math.floor((WIDE + GAP) / Math.max(1, count)) - GAP);
const longest = (groups: readonly unknown[][]) => Math.max(1, ...groups.map((g) => g.length));
const stacked = (states: State[], box: Omit<Box, 'height'>, height: number): Block[] =>
  states.map((state, i) => ({ ...box, y: box.y + i * (height + GAP), height, state }));

function columns(groups: State[][]): Partial<Drawing> {
  const width = wideFor(groups.length);
  const x = (i: number) => EDGE + i * (width + GAP);
  const height = highFor(longest(groups), HIGH - GAP, 6);
  return {
    grounds: groups.map((_, i) => ({ x: x(i), y: EDGE, width, height: HEIGHT })),
    blocks: groups.flatMap((states, i) => stacked(states, { x: x(i) + GAP, y: EDGE + GAP, width: width - 2 * GAP }, height)),
  };
}

/** So many lanes are always seen, however much is in the first ones. */
const LANES = 3;
function lanes(rows: State[][][]): Partial<Drawing> {
  const width = wideFor(longest(rows));
  const height = highFor(rows.reduce((sum, cells) => sum + longest(cells), 0), HIGH - rows.length * 2 * GAP, 6);
  const most = Math.floor((HIGH / Math.min(LANES, rows.length) - 2 * GAP) / (height + GAP));
  const drawing = { grounds: [] as Box[], blocks: [] as Block[] };
  let y = EDGE;
  for (const all of rows) {
    const cells = all.map((states) => states.slice(0, most));
    const tall = longest(cells) * (height + GAP) + GAP;
    drawing.grounds.push({ x: EDGE, y, width: WIDE, height: tall });
    drawing.blocks.push(...cells.flatMap((states, i) => stacked(states, { x: EDGE + i * (width + GAP) + GAP, y: y + GAP, width: width - 2 * GAP }, height)));
    y += tall + GAP;
  }
  return drawing;
}

const HEAD = 2;
function list(groups: State[][]): Partial<Drawing> {
  const headed = groups.length > 1;
  const heads = headed ? groups.length * (HEAD + 2 * GAP) : 0;
  const height = highFor(groups.reduce((sum, g) => sum + g.length, 0), HIGH - heads, 5);
  const drawing = { words: [] as Box[], blocks: [] as Block[] };
  let y = EDGE;
  for (const states of groups) {
    if (headed) {
      drawing.words.push({ x: EDGE, y, width: 18, height: HEAD });
      y += HEAD + GAP;
    }
    const blocks = stacked(states, { x: EDGE, y, width: 7 }, height);
    drawing.blocks.push(...blocks);
    drawing.words.push(...blocks.map((b) => ({ x: EDGE + 10, y: b.y + Math.floor((height - 1) / 2), width: WIDE - 10, height: 1 })));
    y += states.length * (height + GAP) + GAP;
  }
  return drawing;
}

function map({ things, lines }: { things: { x: number; y: number; state: State }[]; lines: readonly (readonly [number, number])[] }): Partial<Drawing> {
  const [xs, ys] = [things.map((t) => t.x), things.map((t) => t.y)];
  const size = things.length > 40 ? 3 : 5;
  /** The place in the drawing of a place on the map, in the middle when all are on one line. */
  const into = (all: number[], room: number) => {
    const [from, to] = [Math.min(...all), Math.max(...all)];
    return (at: number) => EDGE + Math.round((to > from ? (at - from) / (to - from) : 0.5) * (room - 2 * EDGE - size));
  };
  const [x, y] = [into(xs, WIDTH), into(ys, HEIGHT)];
  const middle = size / 2;
  return {
    blocks: things.map((t) => ({ x: x(t.x), y: y(t.y), width: size, height: size, state: t.state })),
    lines: lines.map(([from, to]) => ({ x1: x(things[from].x) + middle, y1: y(things[from].y) + middle, x2: x(things[to].x) + middle, y2: y(things[to].y) + middle })),
  };
}

const some = (count: number): State[] => Array.from({ length: count });
/** What a page without a thing looks like once there are some. */
const NOTHING_YET: Record<Picture['as'], Partial<Drawing>> = {
  columns: columns([some(3), some(1), some(2), some(2)]),
  list: list([some(6)]),
  lanes: lanes([[some(1), some(1), some(2), some(1)], [some(2), some(0), some(1), some(1)]]),
  map: map({ things: [[0, 0], [0, 2], [1, 1], [2, 0], [2, 2]].map(([x, y]) => ({ x, y, state: undefined })), lines: [[0, 2], [1, 2], [2, 3], [2, 4]] }),
};

function drawn(picture: Picture): Partial<Drawing> {
  if (picture.as === 'map') return picture.things.length ? map(picture) : NOTHING_YET.map;
  if (picture.as === 'lanes') return picture.lanes.flat(2).length ? lanes(picture.lanes) : NOTHING_YET.lanes;
  if (!picture.groups.flat().length) return NOTHING_YET[picture.as];
  return picture.as === 'columns' ? columns(picture.groups) : list(picture.groups.filter((g) => g.length));
}

export function drawingOf(picture: Picture): Drawing {
  const { grounds = [], words = [], blocks = [], lines = [] } = drawn(picture);
  const inside = <B extends Box>(boxes: B[]) => boxes.filter((b) => b.x < WIDTH && b.y < HEIGHT);
  return { grounds: inside(grounds), words: inside(words), blocks: inside(blocks), lines };
}
