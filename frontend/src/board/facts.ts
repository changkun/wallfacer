// What a card says below the title of its task. One function decides it for every layout, by the
// state of the task: what is on a card is what the next decision about it needs, and nothing that
// all cards have in common. No person chooses single facts.
import type { ChangeSize, Task } from '../api/types.gen';
import { openPulls, waitsForHost } from '../landing/line';
import { listed } from '../lib/format';
import { plainText } from '../lib/plainText';
import { isWorking } from '../lib/taskStatus';
import { mainActionFor, type TaskAction } from '../task/actions';
import { usedOf } from '../task/budget';
import { lastWords } from '../task/lastWords';
import { underState, type Note } from '../task/notes';
import { doingNow, needsPerson } from '../task/now';
import { landedIn } from '../task/takeBack';

/** Whether something tells these apart: there is more than one of it. */
export const differ = <T>(all: readonly T[], of: (one: T) => unknown): boolean => new Set(all.map(of)).size > 1;

export interface Around {
  /** All that can be known about the task now, see notesOf. */
  notes: readonly Note[];
  size?: ChangeSize;
  /** Another task takes its changes back. */
  takenBack?: boolean;
  /** The person wants large cards. */
  large?: boolean;
}

export interface CardFacts {
  /** One of them, the most important, or all on a large card. */
  notes: Note[];
  /** What is done now, and since when. */
  doing: { text: string; since: string } | null;
  /** What its agent has left to the person: a question, how it ended, or what went wrong. */
  words: { text: string; failed?: boolean } | null;
  /** How many of its requirements are proven. */
  proven: { shown: number; of: number } | null;
  /** How much of its budget is used, between 0 and 1. */
  budget: { share: number; text: string } | null;
  size: ChangeSize | null;
  /** Where its changes are, once the task is done. */
  landed: { text: string; title?: string; branch?: boolean } | null;
  /** It goes no further without the person. */
  waits: boolean;
  /** The one that moves the task forward. */
  step: TaskAction | null;
}

/** The failures of which the agent, or the program around it, has written more than their name. */
const EXPLAINED = new Set(['agent_error', 'unknown']);

function wordsOf(task: Task, notes: readonly Note[]): (NonNullable<CardFacts['words']> & { asks?: boolean }) | null {
  if (task.status === 'failed') {
    const text = EXPLAINED.has(task.failure_category ?? '') && plainText(task.result);
    return text ? { text, failed: true } : null;
  }
  // It waits for GitHub or another task, or a person has to allow it to begin.
  if (task.status !== 'waiting' || waitsForHost(task) || task.asked?.length || task.held_hooks) return null;
  const last = lastWords(task.result);
  // How it ended says nothing where the reason why it waits is another one.
  return last && (last.asks || !notes.some((n) => !n.proof && (n.tone === 'err' || n.tone === 'warn'))) ? last : null;
}

function provenOf({ status, evidence }: Task): CardFacts['proven'] {
  const [shown, open] = [evidence?.shown ?? 0, evidence?.not_checked ?? 0];
  return status === 'waiting' && shown + open ? { shown, of: shown + open } : null;
}

function budgetOf(task: Task): CardFacts['budget'] {
  const parts = isWorking(task) ? usedOf(task) : [];
  return parts.length ? { share: Math.max(...parts.map((p) => p.share)), text: parts.map((p) => p.text).join(', ') } : null;
}

function landedOf(task: Task): CardFacts['landed'] {
  if (task.status !== 'done') return null;
  const landed = landedIn(task);
  if (landed.length) {
    const branches = [...new Set(landed.flatMap((folder) => task.targets?.[folder] ?? []))];
    return branches.length ? { text: branches.join(', '), title: `Merged into ${listed(branches)}`, branch: true } : { text: 'Merged' };
  }
  if (task.unchanged) return { text: 'No changes' };
  return openPulls(task).length ? { text: 'Not merged', title: openPulls(task).join(', ') } : null;
}

/** A requirement without proof is in their count, and what blocks a task has its name. */
function told(note: Note, counted: boolean): Note[] {
  if (note.proof && counted) return [];
  return [note.names?.length ? { ...note, text: `${note.text} by ${note.names.join(', ')}` } : note];
}

/** What a person deals with before they accept the work: what has failed, what is not proven, and what is asked. */
const isOpen = ({ tone, check, unfinished }: Note) => tone === 'err' || (tone === 'warn' && !!(check || unfinished));

export function factsOf(task: Task, { notes: all, size, takenBack, large }: Around): CardFacts {
  const words = wordsOf(task, all);
  const proven = provenOf(task);
  const doing = task.status === 'in_progress' ? doingNow(task) : null;
  const notes = underState(all, task.status).flatMap((n) => told(n, !!proven))
    .filter((n) => n.text !== doing?.text && (large || n.tone !== 'ok' || task.status === 'backlog'));
  const step = mainActionFor(task);
  return {
    notes: large ? notes : notes.slice(0, 1),
    doing,
    words: words && { text: words.text, failed: words.failed },
    proven,
    budget: budgetOf(task),
    size: task.status === 'done' && size ? size : null,
    landed: takenBack ? null : landedOf(task),
    waits: needsPerson(task),
    // To accept it all the same is in the menu then.
    step: step === 'done' && (words?.asks || all.some(isOpen)) ? null : step,
  };
}
