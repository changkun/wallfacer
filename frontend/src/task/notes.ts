// What a card says about its task beyond the column it stands in: why it waits,
// what came of its checks, what went wrong. Each is a few words with a tone; the
// details are in the tooltip and in the open task.
import type { Task, TaskStatus, TaskUsage } from '../api/types';
import type { HookOutcome, HookRun, LookFile, SenderKind } from '../api/types.gen';
import { fromServer, t, tn } from '../i18n';
import { dateTime, instant, listed, until } from '../lib/format';
import { asksToLook, waitsForHost } from '../landing/line';
import { openPulls } from '../landing/pulls';
import type { Way } from '../landing/way';
import { HOOK_FILE } from '../hooks/hookFiles';
import { hookName } from '../hooks/review';
import { basename } from '../lib/paths';
import { plainText } from '../lib/plainText';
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
  /** The same as text with those names. */
  named?: string;
  /** It is about the requirements without proof, which a card counts. */
  proof?: boolean;
  /** It names pull requests, one of them or all that are open, and what it says where their numbers stand beside it. */
  pull?: { number?: number; text: string };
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

/** What a note about the start says when it is pointed at. */
const WHY = {
  never: (names: string[]) => t('Cancelled or deleted: {0}', names.join(t(', '))),
  byHand: (folder: string) => t('{0} does not allow automatic starts', folder),
  missed: (date: string) => t('Scheduled for {0}, while Wallfacer was not running', date),
};

const NEXT: Note = { text: t('Starts next'), tone: 'neutral', start: true };

/** starts is set for a task that begins when what blocks it is merged. */
function waitsFor(dependencies: Dependency[], starts: boolean): Note | null {
  if (dependencies.some((d) => d.state === 'unknown')) return null;
  if (!dependencies.length) return starts ? NEXT : null;
  const names = (state: Dependency['state']) => dependencies.filter((d) => d.state === state).map((d) => d.name);
  const [never, open] = [names('never'), names('open')];
  if (never.length) return { text: t('Blocker cancelled'), tone: 'err', title: WHY.never(never) };
  if (!open.length) return starts ? NEXT : { text: t('Unblocked'), tone: 'ok' };
  const list = open.join(t(', '));
  return { start: true, tone: 'neutral', title: list, names: open, ...(starts ? { text: t('Starts later'), named: t('Starts after {0}', list) } : { text: t('Blocked'), named: t('Blocked by {0}', list) }) };
}

/** How long the server still starts a task after its date while the board starts nothing by itself (`dateLasts`). */
const DATE_LASTS = 12 * 3600_000;

function starts(at: string | undefined, now: number, implement: boolean, idleBy: string): Note | null {
  const ms = instant(at);
  if (Number.isNaN(ms)) return null;
  if (idleBy) return { start: true, text: t('Manual start'), tone: 'warn', title: WHY.byHand(idleBy) };
  if (ms > now) return { start: true, text: t('Starts {0}', until(ms, now)), tone: 'neutral', title: dateTime(ms, now) };
  if (implement || now - ms < DATE_LASTS) return { start: true, text: t('Queued'), tone: 'neutral', title: t('Scheduled for {0}', dateTime(ms, now)) };
  return { start: true, text: t('Missed start'), tone: 'warn', title: WHY.missed(dateTime(ms, now)) };
}

/** The requirements for which its agent shows nothing, or that it shows nothing at all for its changes. */
function unchecked({ evidence }: Task): Note | null {
  if (evidence?.nothing) return { text: EVIDENCE.none, tone: 'warn', check: true };
  const n = evidence?.not_checked ?? 0;
  return n ? { text: t('{0} not checked', n), tone: 'warn', title: tn(n, '{0} requirement', '{0} requirements'), check: true, proof: true } : null;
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
export function questionOf(task: Judged & Pick<Task, 'landing' | 'held_hooks' | 'question' | 'result'>): string {
  if (task.status !== 'waiting' || waitsForHost(task) || task.asked?.length || task.held_hooks || isCutOff(task)) return '';
  if (task.question) return task.question;
  const last = lastWords(task.result);
  return last?.asks ? last.text : '';
}

/**
 * Whether a person has to settle something before they accept the work that waits for them: its
 * merge was stopped, its agent was ended in the middle or has had its turns, a hook or a review
 * has not passed it or could not run, a requirement has no proof, or its agent asks something.
 * To accept it is not the next step then, on its card and on its page alike. What its pull
 * request says does not count: that is about the work that is there already, and to accept what
 * waits is what brings it up to date.
 */
export function leavesOpen(task: Judged & Pick<Task, 'hooks' | 'landing' | 'held_hooks' | 'evidence' | 'question' | 'result' | 'inbox' | 'alone'>, turnsAlone: number): boolean {
  if (task.status !== 'waiting' || waitsForHost(task)) return false;
  const { landing, evidence } = task;
  return !!landing?.stop || isCutOff(task) || !!pause(task, turnsAlone) || ended(task, 'failed') || ended(task, 'impossible')
    || !!evidence?.nothing || !!evidence?.not_checked || !!questionOf(task);
}

type Refusal = Exclude<HookOutcome, 'passed'>;
/** How one of the hooks has ended. A review that failed has not passed the work. */
const ONE: Record<Refusal, (name: string) => string> = {
  failed: (name) => t('{0} failed', { as: 'hook' }, name), impossible: (name) => t('{0} could not run', name), stopped: (name) => t('{0} was interrupted', name),
};
/** How several of them have ended. Those that judge the work are checks. */
const SEVERAL: Record<Refusal, (n: number, areChecks: boolean) => string> = {
  failed: (n, areChecks) => (areChecks ? t('{0} checks failed', n) : t('{0} hooks failed', n)),
  impossible: (n, areChecks) => (areChecks ? t('{0} checks could not run', n) : t('{0} hooks could not run', n)),
  stopped: (n) => t('{0} hooks were interrupted', n),
};

/**
 * The commands and agents of the workspace that have not passed the work, with what a review has
 * found, or those that have not worked after the merge. A person has named them, often with a
 * sentence, so a name stands in quotation marks, but for that of a review, which is ours.
 */
function hooked(task: Task, moment: 'done' | 'landed' = 'done'): Note | null {
  const runs = (task.hooks ?? []).filter((r) => (r.moment === moment || (moment === 'done' && r.kind === 'review')) && !isOutdated(task, r));
  const failed = runs.filter((r) => r.outcome === 'failed');
  if (failed.length === 1 && failed[0].problems) return { text: tn(failed[0].problems, '{1} found {0} problem', '{1} found {0} problems', hookName(failed[0])), tone: 'err', check: true };
  const reviews = new Map(runs.filter((r) => r.kind === 'review').map((r) => [r.name, hookName(r)]));
  const ended = (outcome: HookOutcome) => [...new Set(runs.filter((r) => r.outcome === outcome).map((r) => r.name))];
  function note(outcome: Refusal, tone: Tone): Note | null {
    const names = ended(outcome);
    if (!names.length) return null;
    if (names.length > 1) return { text: SEVERAL[outcome](names.length, moment === 'done'), tone, title: names.map((name) => reviews.get(name) ?? name).join(t(', ')), check: true };
    const review = reviews.get(names[0]);
    const text = !review ? ONE[outcome](`“${names[0]}”`) : outcome === 'failed' ? t('{0} failed', { as: 'review' }, review) : ONE[outcome](review);
    return { text, tone, check: true };
  }
  // Before the merge it is the person who has stopped one.
  return note('failed', 'err') ?? note('impossible', 'warn') ?? (moment === 'landed' ? note('stopped', 'warn') : null);
}

/** The hooks of a repository that the person has to allow before the task goes on, or anything follows its merge. */
const toAllow = ({ held_hooks: held }: Task): Note | null => (held ? { text: LANDING_PROBLEM.hooks, tone: 'warn', title: t('From {0} of {1}', HOOK_FILE, basename(held.folder)) } : null);

/** Whether a person has stopped its agent, which takes a moment to end. */
export const isStopping = (task: Pick<Task, 'status' | 'failure_category'>): boolean => task.status === 'in_progress' && task.failure_category === 'stopped';

/** Whether its agent works because its changes did not fit what others have merged. */
export const resolvesConflict = (task: Pick<Task, 'inbox'>): boolean => !!task.inbox?.some((m) => m.about === 'conflict');

export function conflict({ targets }: Pick<Task, 'targets'>): Note {
  const branches = [...new Set(Object.values(targets ?? {}))];
  return { text: t('Resolving conflict'), tone: 'run', title: branches.length ? t('With {0}', listed(branches)) : undefined };
}

/** What the agent has not been given: what people have written, and other tasks. Wallfacer's own messages are about what the card says already. */
function unread(task: Task): Note[] {
  if (isOver(task)) return [];
  const from = (kind: SenderKind) => unreadOf(task).filter((m) => m.from.kind === kind).length;
  const [own, others] = [from('person'), from('task')];
  const note = (text: string): Note => ({ text, tone: 'neutral' });
  return [
    ...(own ? [note(tn(own, 'Message queued', '{0} messages queued'))] : []),
    ...(others ? [note(tn(others, '{0} unread message', '{0} unread messages'))] : []),
  ];
}

function awaits({ asked }: Task): Note | null {
  if (!asked?.length) return null;
  const names = asked.map((q) => `“${senderName(q)}”`);
  if (names.length > 1) return { text: t('Waiting for {0} answers', names.length), tone: 'neutral', title: t('Asked: {0}', names.join(t(', '))) };
  return { text: t('Waiting for {0}', { as: 'task' }, names[0]), tone: 'neutral' };
}

function paused(task: Task, turnsAlone: number): Note | null {
  const text = pause(task, turnsAlone);
  return text ? { text, tone: 'warn', title: t('Reply to continue') } : null;
}

/** What somebody of the organization has written, and the person has not seen. */
function written({ remarks }: Task): Note | null {
  const last = remarks?.findLast((r) => r.unread);
  return last ? { text: last.name ? t('New message from {0}', last.name) : t('New message from someone'), tone: 'warn', title: last.text } : null;
}

/** What follows the turn of a task whose work was accepted before. */
const AFTERWARDS: Record<Way, string> = { merge: t('Merges next'), pull: t('Pull request next'), update: t('Pushes next') };

export function notesOf(task: Task, { now, dependencies, way = 'merge', takenBack, pull, look = [], turnsAlone = 0, implement = false, idleBy = '' }: Around): Note[] {
  const notes: (Note | null)[] = [written(task)];
  switch (task.status) {
    case 'backlog':
      // Who starts a task has decided about its date and what it is blocked by.
      if (task.queued_at) notes.push(NEXT);
      else notes.push(waitsFor(dependencies, !!task.starts_when_ready), starts(task.scheduled_at, now, implement, idleBy));
      break;
    case 'in_progress':
      if (isStopping(task)) notes.push({ text: t('Stopping'), tone: 'run' });
      else if (resolvesConflict(task)) notes.push(conflict(task));
      else if (task.landing) notes.push({ text: AFTERWARDS[way], tone: 'run' });
      break;
    case 'failed':
      notes.push({ text: labelOf(FAILURE, task.failure_category, FAILURE.unknown) || t('Failed'), tone: 'err' });
      break;
    case 'waiting':
      if (task.held_hooks) notes.push(toAllow(task));
      else if (task.landing?.stop) notes.push({ text: LANDING_PROBLEM[task.landing.stop.problem] ?? LANDING_PROBLEM.other, tone: asksToLook(task.landing.stop) ? 'warn' : 'err', title: plainText(fromServer(task.landing.stop.text)) });
      if (isCutOff(task)) notes.push({ text: labelOf(FAILURE, task.failure_category, FAILURE.unknown), tone: 'warn' });
      if (waitsForHost(task) && !pull) notes.push({ text: openPulls(task).length ? t('Waiting for {0}', { as: 'pull request' }, listed(openPulls(task))) : t('Waiting for pull request'), tone: 'neutral', pull: { text: t('Waiting for pull request') } });
      if (look.length && !waitsForHost(task)) notes.push({ text: tn(look.length, '{0} file to review', '{0} files to review'), tone: 'warn', title: look.map((f) => f.path).join(t(', ')) });
      notes.push(hooked(task), unchecked(task), awaits(task), paused(task, turnsAlone));
      break;
    case 'done':
      notes.push(toAllow(task), hooked(task, 'landed'));
      if (takenBack) notes.push(takenBack.status === 'done' ? { text: t('Reverted'), tone: 'neutral' } : { text: t('Reverting'), tone: 'run' });
      break;
    case 'cancelled':
      notes.push({ text: TASK_STATUS.cancelled.label, tone: 'neutral' });
      break;
  }
  notes.push(...unread(task));
  if (pull) {
    const { dot, text } = pull.fact;
    notes.push({ text: `#${pull.pull.number} · ${text}`, tone: dot === 'none' ? 'neutral' : dot, title: t('Pull request #{0}', pull.pull.number), check: true, pull: { number: pull.pull.number, text } });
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
