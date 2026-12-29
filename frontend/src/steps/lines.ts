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

const isStep = (row: ActivityRow) => row.kind === 'tool' || row.kind === 'thinking';

/** Puts steps into lines. The one that goes on has a line of its own at the end, and is left out. */
export function linesOf(rows: ActivityRow[], { now, fold = true }: { now?: ActivityRow; fold?: boolean } = {}): Line[] {
  const lines: Line[] = [];
  let chain: Line | undefined;
  const end = () => {
    if (chain) lines.push(...(chain.rows.length < MANY ? chain.rows.map((row, i) => ({ at: chain!.at + i, rows: [row] })) : [chain]));
    chain = undefined;
  };
  rows.forEach((row, at) => {
    if (row === now) return;
    if (!fold || !isStep(row)) {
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

/** Whether there is nothing but steps, which need no second fold where the whole list is folded. */
export const onlySteps = (rows: ActivityRow[]) => rows.every(isStep);
