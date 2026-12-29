// What a card says about its task beyond the column it stands in: why it waits,
// what came of a test, what went wrong. Each is a few words with a tone; the
// details are in the tooltip and in the open task.
import type { Task, TaskStatus, TaskUsage } from '../api/types';
import type { LookFile } from '../api/types.gen';
import { dateTime, instant, plural, until } from '../lib/format';
import { openPulls, waitsForHost } from '../landing/line';
import { FAILURE, LANDING_PROBLEM, labelOf, TASK_STATUS, type Tone } from '../lib/labels';
import type { TaskPull } from '../shipping/state';
import type { Dependency } from './dependencies';
import { pause, senderName, unreadOf } from './messages';

/** All that an agent was given to read, from its cache or not. The budget of a task counts all of it. */
export function inputTokens(usage: TaskUsage): number {
  return usage.input_tokens + usage.cache_read_input_tokens + usage.cache_creation_input_tokens;
}

export interface Note {
  text: string;
  tone: Tone;
  title?: string;
  /** What a test, a review or the host of the code has said about the work. */
  check?: boolean;
}

export interface Around {
  now: number;
  dependencies: Dependency[];
  /** The task that takes its work back. */
  takenBack?: Pick<Task, 'status'>;
  /** Its pull request, and what holds that up, as far as GitHub has said so. */
  pull?: TaskPull;
  /** The changes of its work that a person looks at before they land. */
  look?: LookFile[];
  /** After how many turns without a person a task of the workspace waits for one; 0 is never. */
  turnsAlone?: number;
  /** Whether the workspace starts the tasks of its backlog. */
  implement?: boolean;
  /** Whose rule lets no task start by itself. */
  idleBy?: string;
}

function waitsFor(dependencies: Dependency[]): Note | null {
  if (!dependencies.length || dependencies.some((d) => d.state === 'unknown')) return null;
  const names = (state: Dependency['state']) => dependencies.filter((d) => d.state === state).map((d) => d.name);
  const [never, open] = [names('never'), names('open')];
  if (never.length) {
    return { text: 'Waits for a task that will not be done', tone: 'err', title: `Cancelled or deleted: ${never.join(', ')}` };
  }
  const total = dependencies.length;
  if (!open.length) return { text: total === 1 ? 'What it waited for is done' : `All ${total} tasks it waited for are done`, tone: 'ok' };
  return {
    text: open.length === total ? `Waits for ${plural(total, 'task')}` : `Waits for ${open.length} of ${plural(total, 'task')}`,
    tone: 'warn', title: `Not done: ${open.join(', ')}`,
  };
}

/** How long the server still starts a task after its date while “Implement” is off (`dateLasts`). */
const DATE_LASTS = 12 * 3600_000;

function starts(at: string | undefined, now: number, implement: boolean, idleBy: string): Note | null {
  const ms = instant(at);
  if (Number.isNaN(ms)) return null;
  if (idleBy) return { text: 'Waits for you to start it', tone: 'warn', title: `By a rule of ${idleBy} no task starts by itself, also at its date` };
  if (ms > now) return { text: `Starts ${until(ms, now)}`, tone: 'neutral', title: `${dateTime(ms, now)}. It starts by itself, when there is room` };
  if (implement || now - ms < DATE_LASTS) return { text: 'Starts when there is room', tone: 'neutral', title: `Its time was ${dateTime(ms, now)}` };
  return { text: 'Did not start at its date', tone: 'warn', title: `Its time was ${dateTime(ms, now)}, and Wallfacer was not running. Start it, or give it another date` };
}

/** How many commits of others the work was put on after its test, so that no test has seen the two together. */
export const sinceTest = (task: Pick<Task, 'tested'>): number => Object.values(task.tested ?? {}).reduce((n, { since = 0 }) => n + since, 0);

function tested(task: Task): Note | null {
  const since = sinceTest(task);
  switch (task.last_test_result) {
    case 'pass': return { text: since ? `Test passed, before ${plural(since, 'other change')} came in` : 'Test passed', tone: 'ok' };
    case 'fail': return { text: 'Test failed', tone: 'err' };
    case 'unknown': return { text: 'Test gave no verdict', tone: 'warn' };
    default: return null;
  }
}

function reviewed(task: Task): Note | null {
  switch (task.review_outcome) {
    case 'clean': return { text: 'Review found nothing', tone: 'ok' };
    case 'attacks': return { text: `Review found ${plural(task.review_unresolved ?? 0, 'problem')}`, tone: 'err', title: task.review_headline };
    case 'unfinished': return { text: 'Review not finished', tone: 'warn', title: task.review_reason };
    default: return null;
  }
}

/** The requirements for which its agent shows nothing. */
function unchecked({ evidence }: Task): Note | null {
  const n = evidence?.not_checked ?? 0;
  return n ? { text: `${n} not checked`, tone: 'warn', title: `The agent has not checked ${plural(n, 'requirement')}`, check: true } : null;
}

/** Whether the task waits because its agent was ended in the middle of the work. */
export const isCutOff = (task: Pick<Task, 'status' | 'failure_category'>): boolean => task.status === 'waiting' && !!task.failure_category;

/** The messages of people and of other tasks; Wallfacer's own are about what the card says already. */
function unread(task: Task): Note | null {
  const messages = unreadOf(task).filter((m) => m.from.kind !== 'wallfacer').length;
  if (!messages || task.status === 'done' || task.status === 'cancelled') return null;
  return { text: plural(messages, 'unread message'), tone: 'neutral', title: 'The agent reads them with its next turn' };
}

function awaits({ asked }: Task): Note | null {
  if (!asked?.length) return null;
  const names = asked.map((q) => `“${senderName(q)}”`);
  if (names.length > 1) return { text: `Waits for ${names.length} answers`, tone: 'neutral', title: `Asked: ${names.join(', ')}` };
  return { text: `Waits for an answer from ${names[0]}`, tone: 'neutral' };
}

function paused(task: Task, turnsAlone: number): Note | null {
  const text = pause(task, turnsAlone);
  return text ? { text, tone: 'warn', title: 'Other tasks have written to it. It goes on when you write, too' } : null;
}

/** What somebody of the organization has written, and the person has not seen. */
function written({ remarks }: Task): Note | null {
  const last = remarks?.findLast((r) => r.unread);
  return last ? { text: `${last.name || 'Somebody'} wrote about it`, tone: 'warn', title: last.text } : null;
}

export function notesOf(task: Task, { now, dependencies, takenBack, pull, look = [], turnsAlone = 0, implement = false, idleBy = '' }: Around): Note[] {
  const notes: (Note | null)[] = [written(task)];
  switch (task.status) {
    case 'backlog':
      notes.push(waitsFor(dependencies), starts(task.scheduled_at, now, implement, idleBy));
      break;
    case 'in_progress':
      if (task.is_test_run) notes.push({ text: 'Being tested', tone: 'run' });
      else if (task.landing) notes.push({ text: 'Accepted, merges after this turn', tone: 'run' });
      break;
    case 'failed':
      notes.push({ text: labelOf(FAILURE, task.failure_category, FAILURE.unknown) || 'Failed', tone: 'err' });
      break;
    case 'waiting':
      if (task.landing?.stop) notes.push({ text: LANDING_PROBLEM[task.landing.stop.problem] ?? LANDING_PROBLEM.other, tone: 'err', title: task.landing.stop.text });
      if (isCutOff(task)) notes.push({ text: labelOf(FAILURE, task.failure_category, FAILURE.unknown), tone: 'warn' });
      if (waitsForHost(task) && !pull) notes.push({ text: `Waits for ${openPulls(task).join(' and ') || 'its pull request'} to be merged`, tone: 'neutral', title: 'The task is done when GitHub has merged it' });
      if (look.length && !waitsForHost(task)) notes.push({ text: `${plural(look.length, 'file')} to look at`, tone: 'warn', title: `Need your review before the merge: ${look.map((f) => f.path).join(', ')}` });
      notes.push(unchecked(task), awaits(task), paused(task, turnsAlone));
      break;
    case 'done':
      if (takenBack) notes.push(takenBack.status === 'done' ? { text: 'Reverted', tone: 'pub' } : { text: 'Reverting', tone: 'run' });
      break;
    case 'cancelled':
      notes.push({ text: 'Cancelled', tone: 'pub' });
      break;
  }
  if (task.status !== 'backlog' && task.status !== 'in_progress') notes.push(...[tested(task), reviewed(task)].map((n) => n && { ...n, check: true }));
  notes.push(unread(task));
  if (pull) {
    const { dot, text } = pull.fact;
    notes.push({ text: `#${pull.pull.number} · ${text}`, tone: dot === 'none' ? 'neutral' : dot, title: `Pull request #${pull.pull.number}`, check: true });
  }
  return notes.filter((n) => n !== null);
}

/**
 * The notes as they stand on a card, where the state of the task is said already, by its
 * mark or by its column: first why it is in that state, which needs no mark of its own,
 * then what needs the eye, and then the rest.
 */
export function underState(notes: readonly Note[], status: TaskStatus): Note[] {
  const { tone } = TASK_STATUS[status];
  const isReason = (n: Note) => !n.check && n.tone === tone && tone !== 'neutral';
  const place = (n: Note) => (isReason(n) ? 0 : ['run', 'warn', 'err'].includes(n.tone) ? 1 : 2);
  return [...notes].sort((a, b) => place(a) - place(b)).map((n) => (isReason(n) ? { ...n, tone: 'neutral' } : n));
}
