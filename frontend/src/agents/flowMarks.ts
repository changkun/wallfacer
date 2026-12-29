// Where the marks of a workflow stand in its small drawing: the agents of a stage above each
// other, the stages from left to right, and a way back below for each one that judges the work.
import type { Coordination, Step } from './workflow';

export const SIDE = 32;
const ARROW = 30;
const BETWEEN = 6;
/** More at the same time are counted and not drawn. */
const MOST = 2;
const END = 24;

export interface Mark { step: Step; x: number; y: number }
export interface FlowMarks {
  marks: Mark[];
  /** How many more work at the same time, below the marks of a stage. */
  more: { x: number; y: number; count: number }[];
  arrows: { path: string; both?: boolean }[];
  backs: string[];
  /** The middle of who gets the work. */
  end: { x: number; y: number };
  width: number;
  height: number;
}

const heightOf = (count: number) => count * SIDE + (count - 1) * BETWEEN;

export function flowMarks(stages: Step[][], how: Coordination): FlowMarks {
  // The first one hands out, so the others stand behind it as one stage.
  const [first, ...others] = stages.flat();
  const columns = how === 'lead' && first ? [[first], ...others.length ? [others] : []] : how === 'mesh' ? stages.flat().map((s) => [s]) : stages;
  const shown = columns.map((stage) => stage.slice(0, MOST));
  const tall = Math.max(SIDE, ...shown.map((stage) => heightOf(stage.length)));
  const middle = tall / 2;
  const xOf = (column: number) => column * (SIDE + ARROW);
  const marks = shown.flatMap((stage, column) => stage.map((step, i) => ({ step, x: xOf(column), y: middle - heightOf(stage.length) / 2 + i * (SIDE + BETWEEN) })));
  const at = new Map(marks.map((m) => [m.step.agent, m]));

  const end = { x: xOf(shown.length) + END / 2, y: middle };
  const line = (x: number, both = false) => ({ path: `M${x + 6} ${middle}H${x + ARROW - 7}`, both });
  const arrows = shown.map((_, column) => line(xOf(column) + SIDE, how !== 'sequence' && column < shown.length - 1));
  const backs = marks.flatMap(({ step, x }) => {
    const to = how === 'sequence' ? at.get(step.backTo) : undefined;
    if (!to) return [];
    const [from, back, y] = [x + SIDE / 2, to.x + SIDE / 2, tall + 5];
    return [`M${from} ${y}V${y + 4}a6 6 0 0 1-6 6H${back + 6}a6 6 0 0 1-6-6V${y + 1}`];
  });
  return {
    marks, arrows, backs, end,
    more: columns.flatMap((stage, column) => (stage.length > MOST ? [{ x: xOf(column) + SIDE + 3, y: tall - 2, count: stage.length - MOST }] : [])),
    width: end.x + END / 2, height: tall + (backs.length ? 18 : 0),
  };
}

/** The same in words. */
export function flowInWords(stages: Step[][], how: Coordination): string {
  const name = (s: Step) => s.name || s.agent;
  const all = stages.flat();
  if (how === 'lead') return `${name(all[0])} hands work to ${all.slice(1).map(name).join(', ') || 'nobody'}`;
  if (how === 'mesh') return `${all.map(name).join(', ')} hand work to each other`;
  const backs = all.filter((s) => s.backTo).map((s) => `${name(s)} can send the work back`);
  return [stages.map((stage) => stage.map(name).join(' and ')).join(', then '), ...backs].join('. ');
}
