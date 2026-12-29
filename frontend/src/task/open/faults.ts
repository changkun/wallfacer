// The problems that a review has found, out of the texts of its debate. A reviewer gives each
// problem a name, such as c1-2, with its place, what is wrong, what should be, and how to see it.
// It comes back to them by that name, and the agent answers with "agree c1-2:" or "rebut c1-2:".
// internal/adversarial/debate.go has the form of an answer, and the engine the one of a problem.
import type { ReviewFork, ReviewRound } from '../../api/types.gen';

export interface Said {
  by: 'reviewer' | 'agent';
  round: number;
  at: string;
  /** Markdown */
  text: string;
}

export interface Fault {
  id: string;
  /** The file and its line, as the reviewer has written them. */
  place: string;
  /** What is wrong, in a sentence. */
  says: string;
  expected: string;
  /** How to see it. */
  how: string;
  /** What was said about it after that, in this order. */
  talk: Said[];
  /** Whether the agent agrees, and whether the reviewer has given it up. */
  standing: 'open' | 'confirmed' | 'disputed' | 'dismissed';
}

export interface Findings {
  /** Those that still stand first. */
  faults: Fault[];
  /** What was said and belongs to no problem, or has another form. */
  rest: Said[];
}

const HEAD = /^##\s+(\S+)\s+\[(.+?)\](?:\s+\((re-attack|withdraw)\))?\s*$/;
/** The title of a round and its subject, which say nothing about the change. */
const FRAME = /^(?:# Critic\s+\d+\s+-\s+round\s+\d+\s+attacks|aspect:.*|-{3,})\s*$/;
const ANSWER = /^\W*(agree|concede|rebut|push-back)\s+(c\d+-\d+)\b[\s:*.,-]*/i;

interface Part { head?: RegExpExecArray; lines: string[] }

/** Cuts a text at the lines that match, but not inside of code. */
function parts(text: string, head: RegExp): Part[] {
  const all: Part[] = [{ lines: [] }];
  let code = false;
  for (const line of text.split('\n')) {
    if (line.trimStart().startsWith('```')) code = !code;
    const begins = code ? null : head.exec(line);
    if (begins) all.push({ head: begins, lines: [line.slice(begins[0].length)] });
    else all.at(-1)!.lines.push(line);
  }
  return all;
}

const textOf = (lines: string[]) => lines.join('\n').trim();

/** The text below a name such as "claim:", until the next one. */
function field(lines: string[], name: string): string {
  const from = lines.findIndex((l) => l.trim().toLowerCase().startsWith(`${name}:`));
  if (from < 0) return '';
  const to = lines.findIndex((l, i) => i > from && /^(claim|expected violation|reproduction|reason):/i.test(l.trim()));
  return textOf([lines[from].slice(lines[from].indexOf(':') + 1), ...lines.slice(from + 1, to < 0 ? undefined : to).filter((l) => !FRAME.test(l))]);
}
const withoutFence = (code: string) => code.replace(/^```[^\n]*\n([\s\S]*?)\n?```$/, '$1');

export function faultsOf(forks: readonly ReviewFork[]): Findings {
  const faults: Fault[] = [];
  const rest: Said[] = [];
  const last = (id: string) => faults.findLast((f) => f.id === id);

  function reviewed(round: ReviewRound, say: (text: string) => Said) {
    for (const { head, lines } of parts(round.body, HEAD)) {
      if (!head) {
        const besides = textOf(lines.filter((l) => !FRAME.test(l)));
        if (besides) rest.push(say(besides));
        continue;
      }
      const [, id, place, again] = head;
      const known = again && last(id);
      const says = field(lines, 'claim');
      const how = withoutFence(field(lines, 'reproduction'));
      if (!known) {
        faults.push({ id, place, says: says || textOf(lines), expected: field(lines, 'expected violation'), how, talk: [], standing: 'open' });
      } else if (again === 'withdraw') {
        known.standing = 'dismissed';
        known.talk.push(say(field(lines, 'reason') || textOf(lines)));
      } else {
        known.talk.push(say([says, how && how !== known.how && `\`\`\`\n${how}\n\`\`\``].filter(Boolean).join('\n\n')));
      }
    }
  }

  function answered(round: ReviewRound, say: (text: string) => Said) {
    for (const { head, lines } of parts(round.body, ANSWER)) {
      const text = textOf(lines);
      const fault = head && last(head[2].toLowerCase());
      if (fault) {
        fault.standing = /^(agree|concede)$/i.test(head[1]) ? 'confirmed' : 'disputed';
        if (text) fault.talk.push(say(text));
      } else if (text) rest.push(say(text));
    }
  }

  for (const { rounds } of forks) {
    for (const round of rounds) {
      const by = round.role === 'critic' ? 'reviewer' : 'agent';
      (by === 'reviewer' ? reviewed : answered)(round, (text) => ({ by, round: round.round, at: round.ts, text }));
    }
  }
  const over = (f: Fault) => (f.standing === 'dismissed' ? 1 : 0);
  return { faults: faults.sort((a, b) => over(a) - over(b)), rest };
}
