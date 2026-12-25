// What a card says about its task beyond the column it stands in: why it waits,
// what came of a test, what went wrong. Each is a few words with a tone; the
// details are in the tooltip and in the open task.
import type { Task, TaskUsage } from '../api/types';
import { dateTime, instant, plural, until } from '../lib/format';
import { openPulls, waitsForHost } from '../landing/line';
import { FAILURE, LANDING_PROBLEM, labelOf, type Tone } from '../lib/labels';
import type { TaskPull } from '../shipping/state';
import type { Dependency } from './dependencies';

/** All that an agent was given to read, from its cache or not. The limit of a task counts all of it. */
export function inputTokens(usage: TaskUsage): number {
  return usage.input_tokens + usage.cache_read_input_tokens + usage.cache_creation_input_tokens;
}

export interface Note {
  text: string;
  tone: Tone;
  title?: string;
}

export interface Around {
  now: number;
  dependencies: Dependency[];
  /** The task that takes its work back. */
  takenBack?: Pick<Task, 'status'>;
  /** Its pull request, and what holds that up, as far as GitHub has said so. */
  pull?: TaskPull;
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

function starts(at: string | undefined, now: number): Note | null {
  const ms = instant(at);
  if (Number.isNaN(ms)) return null;
  const text = ms > now ? `Starts ${until(ms, now)}` : 'Starts when there is room';
  return { text, tone: 'neutral', title: `Not before ${dateTime(ms, now)}, and only while “Implement” is on under Automation` };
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

/** Whether the task stopped because it has used up what it may spend. */
export function outOfBudget(task: Pick<Task, 'failure_category' | 'stop_reason'>): boolean {
  return task.failure_category === 'budget_exceeded' || !!task.stop_reason?.toLowerCase().includes('budget');
}

function unread({ inbox, status }: Task): Note | null {
  const messages = (inbox ?? []).filter((m) => !m.turn && m.from.kind === 'person').length;
  if (!messages || status === 'done' || status === 'cancelled') return null;
  return { text: plural(messages, 'unread message'), tone: 'neutral', title: 'The agent reads what you wrote with its next turn' };
}

export function notesOf(task: Task, { now, dependencies, takenBack, pull }: Around): Note[] {
  const notes: (Note | null)[] = [];
  switch (task.status) {
    case 'backlog':
      notes.push(waitsFor(dependencies), starts(task.scheduled_at, now));
      break;
    case 'in_progress':
      if (task.is_test_run) notes.push({ text: 'Being tested', tone: 'run' });
      else if (task.landing) notes.push({ text: 'Accepted, and lands after this turn', tone: 'run' });
      break;
    case 'failed':
      notes.push({ text: labelOf(FAILURE, task.failure_category, FAILURE.unknown) || 'Failed', tone: 'err' });
      break;
    case 'waiting':
      if (task.landing?.stop) notes.push({ text: LANDING_PROBLEM[task.landing.stop.problem] ?? LANDING_PROBLEM.other, tone: 'err', title: task.landing.stop.text });
      if (outOfBudget(task)) notes.push({ text: FAILURE.budget_exceeded, tone: 'warn' });
      if (waitsForHost(task) && !pull) notes.push({ text: `Waits for ${openPulls(task).join(' and ') || 'its pull request'} to be merged`, tone: 'neutral', title: 'The task is done when GitHub has merged it' });
      break;
    case 'done':
      if (takenBack) notes.push(takenBack.status === 'done' ? { text: 'Taken back', tone: 'pub' } : { text: 'Being taken back', tone: 'run' });
      break;
    case 'cancelled':
      notes.push({ text: 'Cancelled', tone: 'pub' });
      break;
  }
  if (task.status !== 'backlog' && task.status !== 'in_progress') notes.push(tested(task), reviewed(task));
  notes.push(unread(task));
  if (pull) {
    const { dot, text } = pull.fact;
    notes.push({ text: `#${pull.pull.number} · ${text}`, tone: dot === 'none' ? 'neutral' : dot, title: `Pull request #${pull.pull.number}` });
  }
  return notes.filter((n) => n !== null);
}
