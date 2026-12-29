// The lines of the list of steps. Between two things that an agent says it often does a dozen of
// steps, which are one line, so that its words can be read one after the other.
import type { ActivityRow } from './events';

export interface Line {
  /** The number of its first step, by which an open line is known when others are added. */
  at: number;
  /** One step, or all that are folded into the line. */
  rows: ActivityRow[];
}

/** Fewer than this take no room. */
const MANY = 3;

/** One that has started another agent is as much as many steps, and has them inside. */
const isStep = (row: ActivityRow) => (row.kind === 'tool' || row.kind === 'thinking') && !row.within;

const isChain = (line: Line) => line.rows.length > 1;
const single = (rows: ActivityRow[], from = 0): Line[] => rows.map((row, i) => ({ at: from + i, rows: [row] }));

/**
 * Puts steps into lines. The one that goes on has a line of its own at the end, and is left out.
 * In a list that is itself unfolded, a second fold only keeps apart several runs of steps
 * ("several"): if there is one, whoever has opened the list has asked for its steps.
 */
export function linesOf(rows: ActivityRow[], { now, fold = true }: { now?: ActivityRow; fold?: boolean | 'several' } = {}): Line[] {
  if (!fold) return single(rows).filter((line) => line.rows[0] !== now);
  const lines = inChains(rows, now);
  return fold === 'several' && lines.filter(isChain).length === 1 ? lines.flatMap((line) => single(line.rows, line.at)) : lines;
}

function inChains(rows: ActivityRow[], now: ActivityRow | undefined): Line[] {
  const lines: Line[] = [];
  let chain: Line | undefined;
  const end = () => {
    if (chain) lines.push(...(chain.rows.length < MANY ? single(chain.rows, chain.at) : [chain]));
    chain = undefined;
  };
  rows.forEach((row, at) => {
    if (row === now) return;
    if (!isStep(row)) {
      end();
      lines.push({ at, rows: [row] });
      return;
    }
    chain ??= { at, rows: [] };
    chain.rows.push(row);
  });
  end();
  return lines;
}
