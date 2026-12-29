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
  /** The turns in which something has happened, by their numbers. */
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
  /** 0 is an agent at work whose turn has no number. */
  number: number;
  steps: EventReader;
  cut: boolean;
  /** The first line of each run in it, by which one that comes again is known. */
  runs: Set<string>;
  /** Its lines have been read before. */
  again: boolean;
}

const TURN = '{"kind":"turn"';
/** An agent begins with it, each time that it is asked. */
const RUN = '{"kind":"system_init"';
/** What the server puts in place of the rest. */
export const CUT = '"subtype":"truncation_notice"';

export function createTurnsReader(): TurnsReader {
  let turns: Turn[] = [];
  let current: Turn | undefined; // the one that arrives
  let begun = false; // something has arrived since it was asked for
  let live = false; // what arrives is written now, by one agent or by several in turn
  let whole = 0;
  let rest = '';

  function begin(number: number) {
    current = { number, steps: createEventReader(), cut: false, runs: new Set(), again: false };
    turns.push(current);
  }

  /** What is kept of a turn has arrived. One before it can still go on, when several agents work at the same time. */
  function end() {
    current?.steps.finalize();
    if (current?.number === whole + 1) whole++;
    current = undefined;
  }

  function next(number: number) {
    if (!live) end();
    live ||= !number;
    if (live) current = turns.find((t) => t.number === number);
    if (number && !current) begin(number);
  }

  function take(line: string) {
    if (!line) return; // sent while nothing happens
    if (!begun) turns = turns.filter((t) => t.number > 0 && t.number <= whole);
    begun = true;
    if (line.startsWith(TURN)) { next((JSON.parse(line) as AgentEvent).turn ?? 0); return; }
    if (!current) begin(0);
    const turn = current!;
    if (line.startsWith(RUN)) {
      // An agent that has ended is kept, and is still in what is written now while others go on.
      turn.again = turn.runs.has(line);
      turn.runs.add(line);
    }
    if (turn.again) return;
    turn.cut ||= line.includes(CUT);
    turn.steps.push(`${line}\n`);
  }

  return {
    begin() {
      current = undefined;
      begun = live = false;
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
      if (!begun) { // the agents that were at work are not there any more
        turns = turns.filter((t) => t.number > 0 && t.number <= whole);
        return;
      }
      turns.forEach((t) => t.steps.finalize());
      if (!live) whole = Math.max(whole, ...turns.map((t) => t.number));
    },
    turns() {
      const done: TurnDone[] = [];
      for (const { number, steps } of [...turns].sort((a, b) => (a.number || Infinity) - (b.number || Infinity))) {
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
