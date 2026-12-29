// What a card says about its task beyond the column it stands in: why it waits,
// what came of its checks, what went wrong. Each is a few words with a tone; the
// details are in the tooltip and in the open task.
import type { Task, TaskStatus, TaskUsage } from '../api/types';
import type { HookOutcome, HookRun, LookFile, SenderKind } from '../api/types.gen';
import { dateTime, instant, plural, until } from '../lib/format';
import { openPulls, waitsForHost } from '../landing/line';
import type { Way } from '../landing/way';
import { HOOK_FILE } from '../hooks/hookFiles';
import { basename } from '../lib/paths';
import { EVIDENCE, FAILURE, LANDING_PROBLEM, labelOf, TASK_STATUS, type Tone } from '../lib/labels';
import { isOver } from '../lib/taskStatus';
import type { TaskPull } from '../shipping/state';
import type { Dependency } from './dependencies';
import { lastWords } from './lastWords';
import { pause, senderName, unreadOf } from './messages';
import { isOfHook } from './turns';

/** All that an agent was given to read, from its cache or not. The budget of a task counts all of it. */
export function inputTokens(usage: TaskUsage): number {
  return usage.input_tokens + usage.cache_read_input_tokens + usage.cache_creation_input_tokens;
}

export interface Note {
  text: string;
  tone: Tone;
  title?: string;
  /** What a check, a review or the host of the code has said about the work. */
  check?: boolean;
  /** When the task begins, which is a part of its state. */
  start?: boolean;
  /** The other tasks that it is about, where there is room for their names. */
  names?: string[];
  /** It is about the requirements without proof, which a card counts. */
  proof?: boolean;
}

export interface Around {
  now: number;
  dependencies: Dependency[];
  /** What becomes of its work once it is accepted. */
  way?: Way;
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
    return { text: 'Blocker cancelled', tone: 'err', title: `Cancelled or deleted: ${never.join(', ')}` };
  }
  if (!open.length) return { text: 'Unblocked', tone: 'ok' };
  return { start: true, text: 'Blocked', tone: 'neutral', title: open.join(', '), names: open };
}

/** How long the server still starts a task after its date while the board starts nothing by itself (`dateLasts`). */
const DATE_LASTS = 12 * 3600_000;

function starts(at: string | undefined, now: number, implement: boolean, idleBy: string): Note | null {
  const ms = instant(at);
  if (Number.isNaN(ms)) return null;
  if (idleBy) return { start: true, text: 'Manual start', tone: 'warn', title: `${idleBy} does not allow automatic starts` };
  if (ms > now) return { start: true, text: `Starts ${until(ms, now)}`, tone: 'neutral', title: dateTime(ms, now) };
  if (implement || now - ms < DATE_LASTS) return { start: true, text: 'Queued', tone: 'neutral', title: `Scheduled for ${dateTime(ms, now)}` };
  return { start: true, text: 'Missed start', tone: 'warn', title: `Scheduled for ${dateTime(ms, now)}, while Wallfacer was not running` };
}

/** The requirements for which its agent shows nothing, or that it shows nothing at all for its changes. */
function unchecked({ evidence }: Task): Note | null {
  if (evidence?.nothing) return { text: EVIDENCE.none, tone: 'warn', check: true };
  const n = evidence?.not_checked ?? 0;
  return n ? { text: `${n} not checked`, tone: 'warn', title: plural(n, 'requirement'), check: true, proof: true } : null;
}

/** Whether the task waits because its agent was ended in the middle of the work. A check that a person stops is not the work, which was done before. */
export const isCutOff = (task: Pick<Task, 'status' | 'failure_category' | 'steps'>): boolean => {
  const last = task.steps?.at(-1);
  return task.status === 'waiting' && !!task.failure_category && !(task.failure_category === 'stopped' && last && isOfHook(last));
};

type Judged = Pick<Task, 'status' | 'failure_category' | 'steps' | 'asked'>;

/**
 * Whether an agent has gone on with the work since a hook has judged it. Once its turn is over the
 * hooks have looked again, unless it was stopped or asks something. A review and the hooks before
 * the merge look again only when the work is accepted, a review also when a person wants it.
 */
export function isOutdated(task: Judged, run: HookRun): boolean {
  const last = task.steps?.findLast((s) => !isOfHook(s));
  const since = instant(last?.started) > instant(run.ended);
  if (run.kind === 'review' || run.moment === 'landing') return since;
  const works = task.status === 'in_progress' && !last?.outcome;
  return run.moment === 'done' && since && (works || !!task.asked?.length || isCutOff(task));
}

const ended = (task: Judged & Pick<Task, 'hooks'>, outcome: HookOutcome) => !!task.hooks?.some((r) => r.outcome === outcome && (r.moment === 'done' || r.moment === 'landing') && !isOutdated(task, r));

/** Whether a hook or a review has refused the work that waits for the person, as it is now. */
export const isRefused = (task: Judged & Pick<Task, 'hooks' | 'landing'>): boolean => task.status === 'waiting' && !waitsForHost(task) && ended(task, 'failed');

/** What its agent has asked the person at the end of its work, or ''. */
export function questionOf(task: Judged & Pick<Task, 'landing' | 'held_hooks' | 'result'>): string {
  if (task.status !== 'waiting' || waitsForHost(task) || task.asked?.length || task.held_hooks || isCutOff(task)) return '';
  const last = lastWords(task.result);
  return last?.asks ? last.text : '';
}

/**
 * Whether the work that waits for the person leaves something open: a hook or a review has not
 * passed it or could not run, a requirement has no proof, or its agent asks something. To
 * accept it is not the next step then.
 */
export const leavesOpen = (task: Judged & Pick<Task, 'hooks' | 'landing' | 'held_hooks' | 'evidence' | 'result'>): boolean => isRefused(task)
  || (task.status === 'waiting' && !waitsForHost(task) && (ended(task, 'impossible') || !!task.evidence?.nothing || !!task.evidence?.not_checked || !!questionOf(task)));

/**
 * The commands and agents of the workspace that have not passed the work, with what a review has
 * found, or those that have not worked after the merge. A person has named them, often with a
 * sentence, so a name stands in quotation marks, but for that of a review, which is ours.
 */
function hooked(task: Task, moment: 'done' | 'landed' = 'done'): Note | null {
  const runs = (task.hooks ?? []).filter((r) => (r.moment === moment || (moment === 'done' && r.kind === 'review')) && !isOutdated(task, r));
  const failed = runs.filter((r) => r.outcome === 'failed');
  if (failed.length === 1 && failed[0].problems) return { text: `${failed[0].name} found ${plural(failed[0].problems, 'problem')}`, tone: 'err', check: true };
  const isReview = (name: string) => runs.some((r) => r.kind === 'review' && r.name === name);
  const ended = (outcome: HookOutcome) => [...new Set(runs.filter((r) => r.outcome === outcome).map((r) => r.name))];
  const note = (names: string[], how: string, tone: Tone): Note | null => (names.length
    ? { text: `${names.length > 1 ? plural(names.length, moment === 'done' ? 'check' : 'hook') : isReview(names[0]) ? names[0] : `“${names[0]}”`} ${how}`, tone, title: names.length > 1 ? names.join(', ') : undefined, check: true } : null);
  // Before the merge it is the person who has stopped one.
  return note(ended('failed'), 'failed', 'err') ?? note(ended('impossible'), 'could not run', 'warn') ?? (moment === 'landed' ? note(ended('stopped'), 'was interrupted', 'warn') : null);
}

/** What its agent has asked the person at the end of its work, or ''. */
export function questionOf(task: Task): string {
  if (task.status !== 'waiting' || waitsForHost(task) || task.asked?.length || task.held_hooks || isCutOff(task)) return '';
  const last = lastWords(task.result);
  return last?.asks ? last.text : '';
}

/**
 * Whether the work that waits for the person leaves something open: a check has not passed it or
 * could not run, a requirement has no proof, or its agent asks something. To accept it is not the
 * next step then.
 */
export const leavesOpen = (task: Task): boolean => task.status === 'waiting' && !waitsForHost(task)
  && (task.landing?.stop?.problem === 'check' || !!questionOf(task) || [hooked(task), unchecked(task), tested(task), reviewed(task)].some((n) => n && n.tone !== 'ok'));

/** The hooks of a repository that the person has to allow before the task goes on, or anything follows its merge. */
const toAllow = ({ held_hooks: held }: Task): Note | null => (held ? { text: 'Hooks to allow', tone: 'warn', title: `From ${HOOK_FILE} of ${basename(held.folder)}` } : null);

/** Whether a person has stopped its agent, which takes a moment to end. */
export const isStopping = (task: Pick<Task, 'status' | 'failure_category'>): boolean => task.status === 'in_progress' && task.failure_category === 'stopped';

/** Whether its agent works because its changes did not fit what others have merged. */
const resolvesConflict = (task: Pick<Task, 'inbox'>): boolean => !!task.inbox?.some((m) => m.about === 'conflict');

function conflict({ targets }: Task): Note {
  const branches = [...new Set(Object.values(targets ?? {}))];
  return { text: 'Resolving conflict', tone: 'run', title: branches.length ? `With ${branches.join(' and ')}` : undefined };
}

/** What the agent has not been given: what people have written, and other tasks. Wallfacer's own messages are about what the card says already. */
function unread(task: Task): Note[] {
  if (isOver(task)) return [];
  const from = (kind: SenderKind) => unreadOf(task).filter((m) => m.from.kind === kind).length;
  const [own, others] = [from('person'), from('task')];
  const note = (text: string): Note => ({ text, tone: 'neutral' });
  return [
    ...(own ? [note(own === 1 ? 'Message queued' : `${own} messages queued`)] : []),
    ...(others ? [note(plural(others, 'unread message'))] : []),
  ];
}

function awaits({ asked }: Task): Note | null {
  if (!asked?.length) return null;
  const names = asked.map((q) => `“${senderName(q)}”`);
  if (names.length > 1) return { text: `Waiting for ${names.length} answers`, tone: 'neutral', title: `Asked: ${names.join(', ')}` };
  return { text: `Waiting for ${names[0]}`, tone: 'neutral' };
}

function paused(task: Task, turnsAlone: number): Note | null {
  const text = pause(task, turnsAlone);
  return text ? { text, tone: 'warn', title: 'Reply to continue' } : null;
}

/** What somebody of the organization has written, and the person has not seen. */
function written({ remarks }: Task): Note | null {
  const last = remarks?.findLast((r) => r.unread);
  return last ? { text: `New message from ${last.name || 'someone'}`, tone: 'warn', title: last.text } : null;
}

/** What follows the turn of a task whose work was accepted before. */
const AFTERWARDS: Record<Way, string> = { merge: 'Merges next', pull: 'Pull request next', update: 'Pushes next' };

export function notesOf(task: Task, { now, dependencies, way = 'merge', takenBack, pull, look = [], turnsAlone = 0, implement = false, idleBy = '' }: Around): Note[] {
  const notes: (Note | null)[] = [written(task)];
  switch (task.status) {
    case 'backlog':
      // Who starts a task has decided about its date and what it is blocked by.
      if (task.queued_at) notes.push({ text: 'Starts next', tone: 'neutral' });
      else notes.push(waitsFor(dependencies), starts(task.scheduled_at, now, implement, idleBy));
      break;
    case 'in_progress':
      if (isStopping(task)) notes.push({ text: 'Stopping', tone: 'run' });
      else if (resolvesConflict(task)) notes.push(conflict(task));
      else if (task.landing) notes.push({ text: AFTERWARDS[way], tone: 'run' });
      break;
    case 'failed':
      notes.push({ text: labelOf(FAILURE, task.failure_category, FAILURE.unknown) || 'Failed', tone: 'err' });
      break;
    case 'waiting':
      if (task.held_hooks) notes.push(toAllow(task));
      else if (task.landing?.stop) notes.push({ text: LANDING_PROBLEM[task.landing.stop.problem] ?? LANDING_PROBLEM.other, tone: 'err', title: task.landing.stop.text });
      if (isCutOff(task)) notes.push({ text: labelOf(FAILURE, task.failure_category, FAILURE.unknown), tone: 'warn' });
      if (waitsForHost(task) && !pull) notes.push({ text: `Waiting for ${openPulls(task).join(' and ') || 'pull request'}`, tone: 'neutral' });
      if (look.length && !waitsForHost(task)) notes.push({ text: `${plural(look.length, 'file')} to review`, tone: 'warn', title: look.map((f) => f.path).join(', ') });
      notes.push(hooked(task), unchecked(task), awaits(task), paused(task, turnsAlone));
      break;
    case 'done':
      notes.push(toAllow(task), hooked(task, 'landed'));
      if (takenBack) notes.push(takenBack.status === 'done' ? { text: 'Reverted', tone: 'pub' } : { text: 'Reverting', tone: 'run' });
      break;
    case 'cancelled':
      notes.push({ text: 'Cancelled', tone: 'pub' });
      break;
  }
  notes.push(...unread(task));
  if (pull) {
    const { dot, text } = pull.fact;
    notes.push({ text: `#${pull.pull.number} · ${text}`, tone: dot === 'none' ? 'neutral' : dot, title: `Pull request #${pull.pull.number}`, check: true });
  }
  return notes.filter((n) => n !== null);
}

/**
 * Those that stand beside the state in the open task: what goes on, and what needs the
 * person. What was checked, what waits by itself and why the task has failed have their places
 * below.
 */
export const besideState = (notes: readonly Note[], status: TaskStatus): Note[] => notes
  .filter((n) => n.start || (!n.check && ['run', 'warn', status !== 'failed' && 'err'].includes(n.tone)));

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
