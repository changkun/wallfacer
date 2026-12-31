// What a card says below the title of its task. One function decides it for every layout, by the
// state of the task: what is on a card is what the next decision about it needs, and nothing that
// all cards have in common. No person chooses single facts.
import type { AgentAction, ChangeSize, Task } from '../api/types.gen';
import { t } from '../i18n';
import { waitsForHost } from '../landing/line';
import { currentPulls, type TaskPullRef } from '../landing/pulls';
import { listed } from '../lib/format';
import { plainText } from '../lib/plainText';
import { isWorking } from '../lib/taskStatus';
import { usedOf } from '../task/budget';
import { lastWords } from '../task/lastWords';
import { questionOf, underState, type Note } from '../task/notes';
import { doingNow, needsPerson, provenOf, type Doing } from '../task/now';
import { landedIn } from '../task/takeBack';

/** Whether something tells these apart: there is more than one of it. */
export const differ = <T>(all: readonly T[], of: (one: T) => unknown): boolean => new Set(all.map(of)).size > 1;

export interface Around {
  /** All that can be known about the task now, see notesOf. */
  notes: readonly Note[];
  size?: ChangeSize;
  /** What its agent does at this moment. */
  action?: AgentAction;
  /** Another task takes its changes back. */
  takenBack?: boolean;
  /** The person wants large cards. */
  large?: boolean;
}

export interface CardFacts {
  /** One of them, the most important, or all on a large card. */
  notes: Note[];
  /** What is done now, and since when. */
  doing: Doing | null;
  /** What its agent has left to the person: a question, how it ended, or what went wrong. */
  words: { text: string; failed?: boolean } | null;
  /** How many of its requirements are proven. */
  proven: { shown: number; of: number } | null;
  /** How much of its budget is used, between 0 and 1. */
  budget: { share: number; text: string } | null;
  size: ChangeSize | null;
  /** The pull requests that its work is in, or through which it was merged. */
  pulls: TaskPullRef[];
  /** Where its changes are, once the task is done, unless a pull request says it. */
  landed: { text: string; title?: string; branch?: boolean } | null;
  /** It goes no further without the person. */
  waits: boolean;
}

/** The failures of which the agent, or the program around it, has written more than their name. */
const EXPLAINED = new Set(['agent_error', 'unknown']);

function wordsOf(task: Task, notes: readonly Note[]): CardFacts['words'] {
  if (task.status === 'failed') {
    const text = EXPLAINED.has(task.failure_category ?? '') && plainText(task.result);
    return text ? { text, failed: true } : null;
  }
  const question = questionOf(task);
  if (question) return { text: question };
  // It waits for GitHub or another task, or a person has to allow it to begin.
  if (task.status !== 'waiting' || waitsForHost(task) || task.asked?.length || task.held_hooks) return null;
  const last = lastWords(task.result);
  // How it ended says nothing where the reason why it waits is another one.
  return last && !notes.some((n) => !n.proof && (n.tone === 'err' || n.tone === 'warn')) ? { text: last.text } : null;
}

function budgetOf(task: Task): CardFacts['budget'] {
  const parts = isWorking(task) ? usedOf(task) : [];
  return parts.length ? { share: Math.max(...parts.map((p) => p.share)), text: parts.map((p) => p.text).join(t(', ')) } : null;
}

function landedOf(task: Task, pulls: readonly TaskPullRef[]): CardFacts['landed'] {
  if (task.status !== 'done') return null;
  const byPull = pulls.filter((p) => p.state === 'merged').map((p) => p.folder);
  const landed = landedIn(task).filter((folder) => !byPull.includes(folder));
  if (landed.length) {
    const branches = [...new Set(landed.flatMap((folder) => task.targets?.[folder] ?? []))];
    return branches.length ? { text: branches.join(t(', ')), title: t('Merged into {0}', listed(branches)), branch: true } : { text: t('Merged') };
  }
  if (byPull.length) return null;
  if (task.unchanged) return { text: t('No changes') };
  return pulls.length ? { text: t('Not merged') } : null;
}

/** Whether the card has all the numbers that a note names. Of several open ones the note says which it means. */
const hasNumbers = ({ number }: NonNullable<Note['pull']>, pulls: readonly TaskPullRef[]) => (
  number === undefined ? pulls.length > 0 : pulls.length === 1 && pulls[0].number === number);

/** A requirement without proof is in their count, a pull request has its number beside the note, and what blocks a task has its name. */
function told(note: Note, counted: boolean, pulls: readonly TaskPullRef[]): Note[] {
  if (note.proof && counted) return [];
  if (note.pull && hasNumbers(note.pull, pulls)) return [{ ...note, text: note.pull.text }];
  return [note.names?.length ? { ...note, text: t('Blocked by {0}', note.names.join(t(', '))) } : note];
}

export function factsOf(task: Task, { notes: all, size, action, takenBack, large }: Around): CardFacts {
  const words = wordsOf(task, all);
  const proven = provenOf(task);
  const pulls = takenBack ? [] : currentPulls(task);
  const doing = task.status === 'in_progress' ? doingNow(task, action) : null;
  const notes = underState(all, task.status).flatMap((n) => told(n, !!proven, pulls))
    .filter((n) => n.text !== doing?.text && (large || n.tone !== 'ok' || task.status === 'backlog'));
  return {
    notes: large ? notes : notes.slice(0, 1),
    doing,
    words,
    proven,
    budget: budgetOf(task),
    size: task.status === 'done' && size ? size : null,
    pulls,
    landed: takenBack ? null : landedOf(task, pulls),
    waits: needsPerson(task),
  };
}
