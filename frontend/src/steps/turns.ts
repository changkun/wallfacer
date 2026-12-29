// Reads the output of a task, which names each turn on a line before what the agent did in it.
// So the output can be asked for again from the last turn that is whole.

import type { AgentEvent } from '../api/types';
import { createEventReader, NOT_BEGUN, type ActivityRow, type EventReader, type Now } from './events';

export interface TurnsReader {
  /** The output of the turns after whole() is asked for again. They stay until it arrives. */
  begin(): void;
  push(chunk: string): void;
  finalize(): void;
  rows(): ActivityRow[];
  answer(): string;
  /** What the agent of the turn that arrives is at. */
  now(): Now;
  /** How long the last turn took. */
  took(): number | undefined;
  /** The last turn of which everything has arrived. */
  whole(): number;
  /** Whether the server has cut off the output of a turn, which was too long to keep. */
  cut(): boolean;
}

interface Turn {
  /** 0 is the present one, which the server has not numbered yet. */
  number: number;
  steps: EventReader;
  cut: boolean;
}

const TURN = '{"kind":"turn"';
/** What the server puts in place of the rest. */
export const CUT = '"subtype":"truncation_notice"';

export function createTurnsReader(): TurnsReader {
  let turns: Turn[] = [];
  let current: Turn | undefined; // the one that arrives
  let whole = 0;
  let rest = '';

  function next(number: number) {
    if (current) end();
    else turns = turns.filter((t) => t.number > 0 && t.number <= whole);
    current = { number, steps: createEventReader(), cut: false };
    turns.push(current);
  }

  function end() {
    current?.steps.finalize();
    whole = current?.number || whole;
  }

  function take(line: string) {
    if (line.startsWith(TURN)) { next((JSON.parse(line) as AgentEvent).turn ?? 0); return; }
    if (!line) return; // sent while nothing happens
    if (!current) next(0);
    current!.cut ||= line.includes(CUT);
    current!.steps.push(`${line}\n`);
  }

  /** The turns in which something has happened. */
  const shown = () => turns.filter((t) => t.steps.rows().length || t.steps.answer());

  return {
    begin() {
      current = undefined;
      rest = '';
    },
    push(chunk) {
      const lines = (rest + chunk).split('\n');
      rest = lines.pop()!;
      lines.forEach(take);
    },
    finalize() {
      take(rest);
      rest = '';
      if (current) end();
      else turns = turns.filter((t) => t.number > 0); // the present one is not there any more
    },
    rows: () => shown().flatMap(({ number, steps }, i, all) => {
      const rows = steps.rows().filter((r) => r.kind !== 'turn');
      const turn = number || (all[i - 1]?.number ?? 0) + 1;
      if (i > 0) rows.unshift({ kind: 'turn', label: `Turn ${turn}`, turn });
      // What an agent said at the end of an earlier turn is a step of the task.
      if (i < all.length - 1 && steps.answer()) rows.push({ kind: 'text', label: 'note', summary: steps.answer() });
      return rows;
    }),
    answer: () => shown().at(-1)?.steps.answer() ?? '',
    now: () => current?.steps.now() ?? NOT_BEGUN,
    took: () => shown().at(-1)?.steps.took(),
    whole: () => whole,
    cut: () => turns.some((t) => t.cut),
  };
}
