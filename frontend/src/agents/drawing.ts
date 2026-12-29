// Where the parts of a workflow are drawn, from the task to the person who gets the work. The
// drawing always fits the width that it has: a fixed order goes from left to right, or downwards
// where there is no room; in the other two the first agent stands above those it hands work to.
import type { Coordination, Step } from './workflow';

export const TASK = ':task';
export const PERSON = ':person';
/** The place of the first agent, while there is none. */
export const FIRST = ':first';

export interface Box { id: string; x: number; y: number; width: number }
/** "next" comes after, "hands" gets work from, "any" goes both ways. */
export interface Line { from: string; to: string; kind: 'next' | 'hands' | 'any'; path: string }
/** The way back of an agent that judges the work, the middle of the words on it, and how wide they can be. */
export interface Back { from: string; to: string; atMost: number; path: string; x: number; y: number; room: number }
/** Where an agent can be put in, by its middle: as the stage that is then at this place. */
export interface Gap { at: number; x: number; y: number }
export interface Drawing { boxes: Box[]; lines: Line[]; backs: Back[]; gaps: Gap[]; height: number }

export const HEIGHT = 56;
const WIDEST = 176;
const NARROWEST = 104;
/** Where columns stand side by side without an arrow, on a phone. */
const TIGHT = 96;
const BESIDE = 12;
/** Long enough for the button that puts an agent in. */
const ARROW = 44;
const SHORT_ARROW = 16;
/** Between agents that hand work to each other. */
const BOTH_WAYS = 20;
/** The task and the person. */
const END = 60;
/** For each way back: below the drawing, or at its side. */
const LANE = 28;
const SIDE_LANE = 64;
const ROUND = 8;

const widthFor = (columns: number, between: number, room: number) => Math.min(WIDEST, Math.floor((room - (columns - 1) * between) / columns));
const perRow = (count: number, between: number, room: number) => Math.max(1, Math.min(count, Math.floor((room + between) / (TIGHT + between))));
const isEnd = (id: string) => id === TASK || id === PERSON;

/** A row in the middle of the width. */
function row(ids: string[], y: number, between: number, room: number): Box[] {
  const width = isEnd(ids[0]) ? END : widthFor(ids.length, between, room);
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

/** How wide each agent is when all stages stand side by side. */
const acrossWidth = (stages: number, room: number) => widthFor(stages, ARROW, room - 2 * (END + ARROW));

function across(stages: string[][], room: number): Box[] {
  const width = acrossWidth(stages.length - 2, room);
  const most = Math.max(...stages.map((s) => s.length));
  const widths = stages.map(([id]) => (isEnd(id) ? END : width));
  let x = (room - widths.reduce((sum, w) => sum + w, 0) - (stages.length - 1) * ARROW) / 2;
  return stages.flatMap((stage, column) => {
    const boxes = stage.map((id, i) => ({ id, width: widths[column], x, y: ((most - stage.length) / 2 + i) * (HEIGHT + BESIDE) }));
    x += widths[column] + ARROW;
    return boxes;
  });
}
function down(stages: string[][], room: number): Box[] {
  let y = 0;
  return stages.flatMap((stage) => {
    const boxes = rows(stage, y, BESIDE, room);
    y = boxes.at(-1)!.y + HEIGHT + ARROW;
    return boxes;
  });
}

/** The first agent between the task and the person. */
function topRow(first: string, room: number): Box[] {
  const between = room >= 2 * (END + ARROW) + NARROWEST ? ARROW : SHORT_ARROW;
  const width = Math.min(WIDEST, room - 2 * (END + between));
  const left = (room - width) / 2;
  return [
    { id: TASK, x: left - between - END, y: 0, width: END }, { id: first, x: left, y: 0, width },
    { id: PERSON, x: left + width + between, y: 0, width: END },
  ];
}

function pathOf(a: Box, b: Box): string {
  const below = b.y >= a.y + HEIGHT;
  if (!below && a.y < b.y + HEIGHT) return sideways(a, b);
  const [x1, x2] = [a.x + a.width / 2, b.x + b.width / 2];
  const [y1, y2] = below ? [a.y + HEIGHT, b.y] : [a.y, b.y + HEIGHT];
  const middle = (y1 + y2) / 2;
  return `M${x1} ${y1}C${x1} ${middle} ${x2} ${middle} ${x2} ${y2}`;
}
function sideways(a: Box, b: Box): string {
  const right = b.x >= a.x;
  const [x1, x2] = right ? [a.x + a.width, b.x] : [a.x, b.x + b.width];
  const [y1, y2, middle] = [a.y + HEIGHT / 2, b.y + HEIGHT / 2, (x1 + x2) / 2];
  return `M${x1} ${y1}C${middle} ${y1} ${middle} ${y2} ${x2} ${y2}`;
}

const heightOf = (boxes: Box[]) => Math.max(0, ...boxes.map((b) => b.y + HEIGHT));
const byId = (boxes: Box[]) => new Map(boxes.map((b) => [b.id, b]));

/** The ways back below the drawing, the widest one lowest. */
function backsBelow(judges: Step[], boxes: Box[]): Back[] {
  const at = byId(boxes);
  const bottom = heightOf(boxes);
  const middle = (id: string) => at.get(id)!.x + at.get(id)!.width / 2;
  const span = (s: Step) => middle(s.agent) - middle(s.backTo);
  return judges.toSorted((a, b) => span(a) - span(b)).map((s, i) => {
    // Beside each other, so that two that end at one agent are two arrows.
    const [x1, x2, y] = [middle(s.agent) - i * 6, middle(s.backTo) + i * 6, bottom + LANE * (i + 1) - 8];
    const [y1, y2] = [at.get(s.agent)!.y + HEIGHT, at.get(s.backTo)!.y + HEIGHT];
    return {
      from: s.agent, to: s.backTo, atMost: s.atMost, x: (x1 + x2) / 2, y, room: x1 - x2 - 2 * ROUND,
      path: `M${x1} ${y1}V${y - ROUND}Q${x1} ${y} ${x1 - ROUND} ${y}H${x2 + ROUND}Q${x2} ${y} ${x2} ${y - ROUND}V${y2}`,
    };
  });
}
/** The ways back at the right of the drawing, the longest one outermost. */
function backsBeside(judges: Step[], boxes: Box[], room: number): Back[] {
  const at = byId(boxes);
  const span = (s: Step) => at.get(s.agent)!.y - at.get(s.backTo)!.y;
  return judges.toSorted((a, b) => span(a) - span(b)).map((s, i) => {
    const [a, b] = [at.get(s.agent)!, at.get(s.backTo)!];
    const [y1, y2, x] = [a.y + HEIGHT / 2 - i * 6, b.y + HEIGHT / 2 + i * 6, room + SIDE_LANE * (i + 0.5)];
    return {
      from: s.agent, to: s.backTo, atMost: s.atMost, x, y: (y1 + y2) / 2, room: SIDE_LANE,
      path: `M${a.x + a.width} ${y1}H${x - ROUND}Q${x} ${y1} ${x} ${y1 - ROUND}V${y2 + ROUND}Q${x} ${y2} ${x - ROUND} ${y2}H${b.x + b.width}`,
    };
  });
}

function inOrder(stages: Step[][], room: number): Drawing {
  const agents = stages.flat();
  const judges = agents.filter((s) => s.backTo && agents.some((other) => other.agent === s.backTo));
  // At the edge that the ways back are at, so that none runs behind another agent.
  const ends = new Set(judges.flatMap((s) => [s.agent, s.backTo]));
  const all = [[TASK], ...!stages.length ? [[FIRST]] : stages.map((stage) => stage.map((s) => s.agent).sort((a, b) => Number(ends.has(a)) - Number(ends.has(b)))), [PERSON]];
  const flat = acrossWidth(all.length - 2, room) >= NARROWEST;
  // The ways back at the side leave less width to the rest.
  const left = flat ? room : room - judges.length * SIDE_LANE;
  const boxes = flat ? across(all, room) : down(all, left);
  const at = byId(boxes);
  const lines = all.slice(1).flatMap((stage, i) => all[i].flatMap((from) => stage.map((to): Line => ({
    from, to, kind: 'next', path: (flat ? sideways : pathOf)(at.get(from)!, at.get(to)!),
  }))));
  const gaps = !stages.length ? [] : all.slice(1).map((stage, i): Gap => {
    const [before, after] = [all[i].map((id) => at.get(id)!), at.get(stage[0])!];
    return flat ? { at: i, x: after.x - ARROW / 2, y: heightOf(boxes) / 2 } : { at: i, x: left / 2, y: (heightOf(before) + after.y) / 2 };
  });
  const height = heightOf(boxes) + (flat ? judges.length * LANE : 0);
  return { boxes, lines, gaps, backs: flat ? backsBelow(judges, boxes) : backsBeside(judges, boxes, left), height };
}

function byAgents(agents: string[], how: Coordination, room: number): Drawing {
  const [first, ...others] = agents;
  const boxes = [...topRow(first, room), ...rows(others, HEIGHT + ARROW, how === 'mesh' ? BOTH_WAYS : BESIDE, room)];
  const at = byId(boxes);
  const line = (from: string, to: string, kind: Line['kind']): Line => ({ from, to, kind, path: pathOf(at.get(from)!, at.get(to)!) });
  const lines = [line(TASK, first, 'next'), line(first, PERSON, 'next'), ...others.map((to) => line(first, to, 'hands'))];
  if (how === 'mesh') lines.push(...others.slice(1).map((to, i) => line(others[i], to, 'any')));
  const bottom = heightOf(boxes);
  return { boxes, lines, backs: [], gaps: [{ at: agents.length, x: room / 2, y: bottom + ARROW / 2 }], height: bottom + ARROW };
}

export function draw(stages: Step[][], how: Coordination, room: number): Drawing {
  return how === 'sequence' || !stages.length ? inOrder(stages, room) : byAgents(stages.flat().map((s) => s.agent), how, room);
}
