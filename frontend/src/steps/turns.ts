// Reads the output of a task, which names each turn on a line before what the agent did in it.
// So the output can be asked for again from the last turn that is whole.

import type { AgentEvent } from '../api/types';
import { createEventReader, NOT_BEGUN, type ActivityRow, type EventReader, type Now } from './events';

/** What an agent did in a turn, and what it said at the end of it. */
export interface TurnDone {
  number: number;
  rows: ActivityRow[];
  answer: string;
}

export interface TurnsReader {
  /** The output of the turns after whole() is asked for again. They stay until it arrives. */
  begin(): void;
  push(chunk: string): void;
  finalize(): void;
  /** The turns in which something has happened. */
  turns(): TurnDone[];
  /** What the agent of the turn that arrives is at. */
  now(): Now;
  /** How many tokens the agents have used in all of these turns, as far as they have told. */
  used(): number;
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
    turns() {
      const done: TurnDone[] = [];
      for (const { number, steps } of turns) {
        const rows = steps.rows().filter((r) => r.kind !== 'turn');
        if (rows.length || steps.answer()) done.push({ number: number || (done.at(-1)?.number ?? 0) + 1, rows, answer: steps.answer() });
      }
      return done;
    },
    now: () => current?.steps.now() ?? NOT_BEGUN,
    used: () => turns.reduce((n, t) => n + t.steps.used(), 0),
    whole: () => whole,
    cut: () => turns.some((t) => t.cut),
  };
}
