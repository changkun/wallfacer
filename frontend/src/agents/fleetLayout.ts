// Where the parts of a fleet are drawn. The drawing always fits the width it
// gets: a fixed order goes from left to right, or downwards where there is no
// room; in the other two the first agent stands above those it hands work to.
import type { Coordination, Step } from './flowDraft';

export const TASK = ':task';
export const RESULT = ':result';

export interface Place { x: number; y: number }
export interface Box extends Place { id: string; width: number }
/** "next" comes after, "hands" gets work from, "any" goes both ways. */
export interface Line { from: string; to: string; kind: 'next' | 'hands' | 'any'; path: string }
export interface Drawing { boxes: Box[]; lines: Line[]; height: number }

export const HEIGHT = 50;
const WIDEST = 176;
const NARROWEST = 104;
/** Where columns stand side by side without an arrow, on a phone. */
const TIGHT = 96;
const BESIDE = 12;
const ARROW = 28;
const SHORT_ARROW = 16;
/** Between agents that hand work to each other. */
const BOTH_WAYS = 20;
/** The task and the result, where the agent between them needs the room. */
const END = 64;

const widthFor = (columns: number, between: number, room: number) => Math.min(WIDEST, Math.floor((room - (columns - 1) * between) / columns));
const perRow = (count: number, between: number, room: number) => Math.max(1, Math.min(count, Math.floor((room + between) / (TIGHT + between))));

/** A row in the middle of the width. */
function row(ids: string[], y: number, between: number, room: number): Box[] {
  const width = widthFor(ids.length, between, room);
  const left = (room - ids.length * width - (ids.length - 1) * between) / 2;
  return ids.map((id, i) => ({ id, x: left + i * (width + between), y, width }));
}
/** As many rows as the width needs. */
function rows(ids: string[], y: number, between: number, room: number): Box[] {
  const columns = perRow(ids.length, between, room);
  const all: Box[] = [];
  for (let i = 0; i < ids.length; i += columns) all.push(...row(ids.slice(i, i + columns), y + (i / columns) * (HEIGHT + BESIDE), between, room));
  return all;
}

function across(stages: string[][], room: number): Box[] {
  const width = widthFor(stages.length, ARROW, room);
  const left = (room - stages.length * width - (stages.length - 1) * ARROW) / 2;
  const most = Math.max(...stages.map((s) => s.length));
  return stages.flatMap((stage, column) => stage.map((id, i) => ({
    id, width, x: left + column * (width + ARROW), y: ((most - stage.length) / 2 + i) * (HEIGHT + BESIDE),
  })));
}
function down(stages: string[][], room: number): Box[] {
  let y = 0;
  return stages.flatMap((stage) => {
    const boxes = rows(stage, y, BESIDE, room);
    y = boxes.at(-1)!.y + HEIGHT + ARROW;
    return boxes;
  });
}

/** The first agent between the task and the result. */
function topRow(first: string, room: number): Box[] {
  if (widthFor(3, ARROW, room) >= NARROWEST) return row([TASK, first, RESULT], 0, ARROW, room);
  const width = Math.min(WIDEST, room - 2 * (END + SHORT_ARROW));
  const left = (room - width) / 2;
  return [
    { id: TASK, x: left - SHORT_ARROW - END, y: 0, width: END }, { id: first, x: left, y: 0, width },
    { id: RESULT, x: left + width + SHORT_ARROW, y: 0, width: END },
  ];
}

function pathOf(a: Box, b: Box): string {
  const below = b.y >= a.y + HEIGHT;
  if (below || a.y >= b.y + HEIGHT) {
    const [x1, x2] = [a.x + a.width / 2, b.x + b.width / 2];
    const [y1, y2] = below ? [a.y + HEIGHT, b.y] : [a.y, b.y + HEIGHT];
    const middle = (y1 + y2) / 2;
    return `M${x1} ${y1}C${x1} ${middle} ${x2} ${middle} ${x2} ${y2}`;
  }
  return sideways(a, b);
}
function sideways(a: Box, b: Box): string {
  const right = b.x >= a.x;
  const [x1, x2] = right ? [a.x + a.width, b.x] : [a.x, b.x + b.width];
  const [y1, y2, middle] = [a.y + HEIGHT / 2, b.y + HEIGHT / 2, (x1 + x2) / 2];
  return `M${x1} ${y1}C${middle} ${y1} ${middle} ${y2} ${x2} ${y2}`;
}

const heightOf = (boxes: Box[]) => Math.max(0, ...boxes.map((b) => b.y + HEIGHT));

/** kept has the places of agents that were dragged; it is left out where it does not fit. */
export function draw(stages: Step[][], how: Coordination, room: number, kept: Record<string, Place> = {}): Drawing {
  const agents = stages.flat().map((s) => s.agent);
  if (!agents.length) return { boxes: [], lines: [], height: 0 };

  if (how === 'sequence') {
    const all = [[TASK], ...stages.map((stage) => stage.map((s) => s.agent)), [RESULT]];
    const flat = widthFor(all.length, ARROW, room) >= NARROWEST;
    const boxes = flat ? across(all, room) : down(all, room);
    const box = new Map(boxes.map((b) => [b.id, b]));
    const lines = all.slice(1).flatMap((stage, i) => all[i].flatMap((from) => stage.map((to): Line => ({
      from, to, kind: 'next', path: (flat ? sideways : pathOf)(box.get(from)!, box.get(to)!),
    }))));
    return { boxes, lines, height: heightOf(boxes) };
  }

  const [first, ...others] = agents;
  const usual = [...topRow(first, room), ...rows(others, HEIGHT + ARROW + BESIDE, how === 'mesh' ? BOTH_WAYS : BESIDE, room)];
  const own = usual.map((b) => (Object.hasOwn(kept, b.id) ? { ...b, ...kept[b.id] } : b));
  const boxes = own.every((b) => b.x >= 0 && b.y >= 0 && b.x + b.width <= room) ? own : usual;
  const box = new Map(boxes.map((b) => [b.id, b]));
  const line = (from: string, to: string, kind: Line['kind']): Line => ({ from, to, kind, path: pathOf(box.get(from)!, box.get(to)!) });
  const lines = [line(TASK, first, 'next'), line(first, RESULT, 'next'), ...others.map((to) => line(first, to, 'hands'))];
  if (how === 'mesh') lines.push(...others.slice(1).map((to, i) => line(others[i], to, 'any')));
  return { boxes, lines, height: heightOf(boxes) };
}
