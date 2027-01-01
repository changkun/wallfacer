// What has happened to a task, in sentences. The server keeps a list of events;
// this says what each one means to the person who reads the story of it.
import type { AttachedFile, MessageTopic, Sender, Task, TaskEvent, TaskRecord, TaskStatus } from '../../api/types';
import type { Asked } from '../../api/types.gen';
import { fromServer, t } from '../../i18n';
import { NOT_BEGUN, type Now } from '../../steps/events';
import { instant } from '../../lib/format';
import { TASK_STATUS, type Tone } from '../../lib/labels';
import { plainText } from '../../lib/plainText';
import { senderName } from '../messages';

export interface Entry {
  id: number;
  at: string;
  text: string;
  /** The other task that the sentence ends with. */
  task?: { id: string; name: string };
  /** What was said, in full: a message, the reason of a failure. */
  body?: string;
  /** A person wrote it to the agent. */
  person?: boolean;
  /** It is the text of the task, with which the agent began. */
  first?: boolean;
  /** The state that the task has since then. */
  state?: TaskStatus;
  /** The body is what a program has printed, and no Markdown. */
  printed?: boolean;
  /** What came with a message. */
  files?: AttachedFile[];
  tone: Tone;
}

/** An answer of an agent, and what it was about. */
export interface Answer {
  id: number;
  at: string;
  text: string;
  test: boolean;
  /** It says how a merge was made possible or what another task was told, not what became of the work. */
  aside: boolean;
  /** The agent stopped before it was finished. */
  cut: boolean;
}

type Data = Record<string, unknown>;
const data = (e: TaskEvent): Data => (e.data && typeof e.data === 'object' ? e.data as Data : {});
const text = (v: unknown): string => (typeof v === 'string' ? v.trim() : '');

const BY_ITSELF = new Set(['auto_promote', 'auto_retry', 'auto_test', 'auto_submit']);

/** The sentences by which the story knows what has happened. */
export const HAPPENED = {
  created: t('Created', { as: 'event' }), started: t('Started', { as: 'event' }), startedAlone: t('Started by automation'), resumed: t('Resumed', { as: 'event' }),
  answered: t('Resumed with a message'), waiting: TASK_STATUS.waiting.label, tested: t('Test started by automation'), error: t('Error'),
};

/** What a task was made from without anybody asking. */
const MADE_FROM: Record<string, string> = { issue: t('Created from an issue'), error: t('Created from an error in production') };

/** A part of a task is at work from its first moment. */
const begins = (from: unknown) => !from || from === 'backlog';

function change({ from, to, trigger }: Data): { text: string; tone: Tone } | null {
  const isAlone = BY_ITSELF.has(text(trigger));
  switch (to) {
    case 'in_progress':
      if (trigger === 'sync') return { text: t('Syncing with the base branch'), tone: 'run' };
      if (from === 'committing') return { text: t('Not merged yet, the agent continues'), tone: 'run' };
      if (trigger === 'feedback') return { text: HAPPENED.answered, tone: 'run' };
      if (trigger === 'auto_test') return { text: HAPPENED.tested, tone: 'run' };
      if (begins(from)) return { text: isAlone ? HAPPENED.startedAlone : HAPPENED.started, tone: 'run' };
      return { text: isAlone ? t('Resumed by automation') : HAPPENED.resumed, tone: 'run' };
    case 'waiting':
      if (from === 'committing') return trigger === 'user' ? { text: t('Removed from the queue'), tone: 'neutral' } : { text: t('Not merged'), tone: 'warn' };
      return { text: HAPPENED.waiting, tone: 'warn' };
    case 'committing': return { text: isAlone ? t('Merge started by automation') : t('Merge started'), tone: 'run' };
    case 'done': return { text: TASK_STATUS.done.label, tone: 'ok' };
    case 'failed': return { text: TASK_STATUS.failed.label, tone: 'err' };
    case 'cancelled': return { text: TASK_STATUS.cancelled.label, tone: 'neutral' };
    case 'backlog':
      if (!from) return { text: MADE_FROM[text(trigger)] ?? HAPPENED.created, tone: 'neutral' };
      return { text: isAlone ? t('Moved back to the backlog by automation') : t('Moved back to the backlog'), tone: 'neutral' };
    default: return null;
  }
}

const ROUTINE: Record<string, string> = {
  'routine:created': t('Routine created'),
  'routine:fired': t('Task started'),
  'routine:triggered': t('Run manually'),
  'routine:schedule_updated': t('Schedule changed'),
  'routine:auto_disabled': t('Paused because its task was cancelled'),
};

/** The span of an agent's turn names the turn, and whether it was a test. */
const isTurn = (e: TaskEvent) => e.event_type === 'span_start' && data(e).phase === 'agent_turn';
const turnIn = (label: unknown) => Number(/_(\d+)$/.exec(text(label))?.[1]) || 0;
/** In a workflow only the steps of the task tell that a turn was one of the agent for tests. */
const isTest = (label: unknown, steps: Steps) => text(label).startsWith('test_') || steps.some((s) => s.agent === TESTER && s.turn === turnIn(label));
const TESTER = 'test';
type Steps = NonNullable<TaskRecord['steps']>;

/** Tasks of the versions up to 0.8 have each word of the agents that ran inside the server on record. */
const fromInside = (e: TaskEvent) => data(e).source === 'agentgraph';

/** Messages that ask for no work: what keeps it from being merged, and what another task wants to know. */
const startsAside = ({ about, aside }: Data) => about === 'conflict' || about === 'check' || about === 'merge' || !!aside;
/** What goes with them and asks for nothing. */
const isAside = (message: Data) => startsAside(message) || message.about === 'files';

/** A turn of an agent, as the events tell it. */
export interface TurnSpan { number: number; test: boolean; /** The entry that begins it. */ id: number; at: number; end?: number; endId?: number }

/** The turns in the order in which they began. An agent that is asked again before the task changes its state, such as in a debate, goes on with its turn. */
export function turnsIn(events: TaskEvent[], steps: Steps = []): TurnSpan[] {
  const turns: TurnSpan[] = [];
  let first = 0; // of those since the task has changed its state
  for (const e of events) {
    if (e.event_type === 'state_change') first = turns.length;
    const { phase, label } = data(e);
    if (phase !== 'agent_turn') continue;
    if (e.event_type === 'span_start') {
      const begun = turns.slice(first).find((t) => t.number === turnIn(label));
      if (begun) begun.end = begun.endId = undefined;
      else turns.push({ number: turnIn(label), test: isTest(label, steps), id: e.id, at: instant(e.created_at) });
    }
    const ended = e.event_type === 'span_end' && turns.findLast((t) => t.number === turnIn(label));
    if (ended) [ended.end, ended.endId] = [instant(e.created_at), e.id];
  }
  return turns;
}

/** The answers in the order they were given. */
export function answersOf(events: TaskEvent[], steps: Steps = []): Answer[] {
  const answers: Answer[] = [];
  let test = false;
  let given: Data[] = [];
  for (const e of events) {
    const d = data(e);
    if (isTurn(e)) test = isTest(d.label, steps);
    if (e.event_type === 'message') given.push(d);
    if (e.event_type === 'state_change' && d.from === 'in_progress') given = [];
    if (e.event_type !== 'output' || fromInside(e) || !text(d.result)) continue;
    answers.push({ id: e.id, at: e.created_at, text: text(d.result), test, aside: given.some(startsAside) && given.every(isAside), cut: d.stop_reason === 'max_tokens' || d.stop_reason === 'pause_turn' });
  }
  return answers;
}

/** What the agent has said last about the work itself. */
export const resultOf = (events: TaskEvent[], steps?: Steps): Answer | undefined => answersOf(events, steps).findLast((a) => !a.test && !a.aside);

/** What Wallfacer itself has told the agent, and the report of a test in the history of older tasks. */
const TOLD: Record<MessageTopic | 'test', string> = {
  test: t('Test report sent to the agent'),
  conflict: t('Agent asked to resolve a conflict'),
  check: t('Failed check sent to the agent'),
  verdict: t('Findings sent to the agent'),
  files: t('Agent told about tasks that change the same files'),
  handover: t('Earlier work on the task sent to the agent'),
  parts: t('Progress of the parts sent to the agent'),
  plan: t('New instructions sent to the agent'),
  restart: t('Agent told about the restart'),
  merge: t('Merge problem sent to the agent'),
};

/** The other task of a message, from which or to which it went. */
const taskOf = (side: Partial<Sender>): Entry['task'] => (side.task ? { id: side.task, name: senderName(side) } : undefined);

/** What was said to the agent. */
function received({ from, about, asks, answers }: Data): Pick<Entry, 'text' | 'task' | 'person'> {
  const sender = (from ?? {}) as Partial<Sender>;
  const task = taskOf(sender);
  if (task) return { task, text: asks ? t('Question from') : answers ? t('Answer from') : t('Message from') };
  if (sender.chat) return { text: t('Message from the chat “{0}”', sender.name) };
  if (sender.kind !== 'wallfacer') return { text: t('Message to the agent'), person: true };
  return { text: TOLD[text(about) as keyof typeof TOLD] ?? t('Message from Wallfacer') };
}

/** What the agent has written to another task. */
const sent = ({ to, asks, answers }: Data): Pick<Entry, 'text' | 'task'> => (
  { task: taskOf((to ?? {}) as Partial<Sender>), text: asks ? t('Question to') : answers ? t('Answer to') : t('Message to') });

/** An error as one sentence, and what a program has printed about it. */
function errorOf(d: Data): { sentence: string; output: string } {
  const [said, detail] = [text(d.error) || text(d.message), text(d.detail)];
  const error = fromServer(said);
  if (said.length > 200 || said.includes('\n')) return { sentence: HAPPENED.error, output: [error, detail].filter(Boolean).join('\n\n') };
  return { sentence: plainText(error) || HAPPENED.error, output: detail };
}

/** All that is known about the last error. */
export function problemOf(events: TaskEvent[]): string {
  const last = events.findLast((e) => e.event_type === 'error');
  if (!last) return '';
  const { sentence, output } = errorOf(data(last));
  return [sentence === HAPPENED.error ? '' : sentence, output].filter(Boolean).join('\n\n');
}

/** All the words of a message, those of the comments that went with it too, as the agent was given them. */
const wordsIn = ({ text: said, comments }: Data) => [text(said), ...((comments ?? []) as Asked[]).map((c) => c.words ?? '')].filter(Boolean).join('\n\n');

/**
 * What has happened, the first thing first. What an agent did in a turn, and its answer, are not
 * among it. Of the text that the agent began with there is no event: it is the one of the task, or
 * of an earlier attempt, and stands before its start.
 */
export function entriesOf(events: TaskEvent[], asked?: { prompt: string; files?: AttachedFile[] }): Entry[] {
  const entries: Entry[] = [];
  let told = !asked?.prompt.trim();
  let turned = false; // a turn has begun since the last entry
  const add = (e: TaskEvent, sentence: string, tone: Tone = 'neutral', body = '', more: Pick<Entry, 'task' | 'files' | 'person' | 'state' | 'printed'> = {}) => {
    const last = entries.at(-1);
    // A watcher may report the same thing again and again.
    if (last && !turned && !more.files && last.text === sentence && (last.body ?? '') === body && last.task?.id === more.task?.id) { last.at = e.created_at; return; }
    turned = false;
    entries.push({ id: e.id, at: e.created_at, text: sentence, tone, body: body || undefined, ...more });
  };
  const given = new Set<string>();
  for (const e of events) {
    const d = data(e);
    turned ||= isTurn(e);
    switch (e.event_type) {
      case 'state_change': {
        if (!told && d.to === 'in_progress' && begins(d.from)) {
          told = true;
          entries.push({ id: e.id - 0.5, at: e.created_at, text: t('Message to the agent'), tone: 'neutral', body: asked!.prompt, files: asked!.files, person: true, first: true });
        }
        const said = change(d);
        if (said) add(e, said.text, said.tone, '', { state: d.to as TaskStatus });
        break;
      }
      case 'message':
      case 'letter': {
        // One that was not answered when an agent or the server stopped is given again.
        const again = given.has(text(d.id));
        given.add(text(d.id));
        const said = e.event_type === 'letter' ? sent(d) : received(d);
        if (!again) add(e, said.text, 'neutral', wordsIn(d), { ...said, files: d.files as AttachedFile[] | undefined });
        break;
      }
      case 'error': {
        const { sentence, output } = errorOf(d);
        add(e, sentence, 'err', output, output ? { printed: true } : {});
        break;
      }
      case 'system': {
        if (d.test_prompt) {
          // The server reports the change of the state first, and only here what it was for.
          if (entries.at(-1)?.text === HAPPENED.resumed) entries.pop();
          if (entries.at(-1)?.text !== HAPPENED.tested) add(e, t('Test started'), 'run');
          break;
        }
        const said = ROUTINE[text(d.kind)] ?? plainText(fromServer(text(d.result) || text(d.message)));
        if (said && !fromInside(e)) add(e, said);
        break;
      }
      case 'prompt_round': add(e, t('Task changed in a chat')); break;
      case 'prompt_round_revert': add(e, t('Task change undone')); break;
      // Turns and their answers are the steps, the other spans the timeline, and what a program
      // wrote to its error output is part of the log.
    }
  }
  return entries;
}

/**
 * How the agent of a task has split its work, and each change of that, with the names of the parts
 * one press away. The task keeps them itself, also those of an earlier attempt whose files it goes
 * on with, so each gets its place in the history by its time.
 */
export function plansOf(task: Pick<Task, 'plan' | 'retry_history'>, events: TaskEvent[]): Entry[] {
  const plan = (task.plan ?? []).filter((p) => instant(p.at) >= attemptStart(task));
  return plan.map(({ at, why, added, changed, cancelled }, i) => {
    const next = events.find((e) => instant(e.created_at) > instant(at))?.id ?? (events.at(-1)?.id ?? 0) + 1;
    const names = [added?.length && t('Added: {0}', added.join(t(', '))), changed?.length && t('Changed: {0}', changed.join(t(', '))), cancelled?.length && t('Cancelled: {0}', cancelled.join(t(', ')))];
    return { id: next - 1 + (i + 1) / (plan.length + 1), at, text: why ? t('Parts: {0}', why) : t('Parts changed'), body: names.filter(Boolean).map((line) => `- ${line}`).join('\n') || undefined, tone: 'neutral' };
  });
}

/** Since when the task has the state that it is in, or NaN. */
export const stateStart = (events: TaskEvent[]): number => instant(events.findLast((e) => e.event_type === 'state_change')?.created_at);

/** When the agent began what it is doing now, or NaN. */
function runStart(events: TaskEvent[]): number {
  const start = events.findLast((e) => e.event_type === 'state_change' && data(e).to === 'in_progress');
  return instant(start?.created_at);
}

/** What goes on before the agent of a run has said anything. */
function startOf(events: TaskEvent[]): Now {
  const began = events.findLastIndex((e) => e.event_type === 'state_change' && data(e).to === 'in_progress');
  if (began < 0) return NOT_BEGUN;
  const span = events.slice(began).findLast((e) => (e.event_type === 'span_start' || e.event_type === 'span_end') && ['worktree_setup', 'hook'].includes(text(data(e).phase)));
  if (span?.event_type === 'span_start') {
    const { phase, label } = data(span);
    return { what: phase === 'hook' ? t('Running {0}', text(label)) : t('Setting up the working copy'), since: instant(span.created_at) };
  }
  return { ...NOT_BEGUN, since: instant((span ?? events[began]).created_at) };
}

/** What a task at work is at. Until its agent says something the output ends with the run before. */
export function nowOf({ status }: Pick<Task, 'status'>, events: TaskEvent[], last: Now): Now {
  if (status === 'committing') return { what: t('Committing the changes') };
  const before = last.since !== undefined && last.since < runStart(events);
  return last === NOT_BEGUN || before ? startOf(events) : last;
}

/** When an agent stopped the last time, or NaN. */
export function runEnd(events: TaskEvent[]): number {
  const end = events.findLast((e) => e.event_type === 'state_change' && data(e).from === 'in_progress');
  return instant(end?.created_at);
}

/** The events of the present attempt. */
export function presentOf(events: TaskEvent[], task: Pick<Task, 'retry_history'>): TaskEvent[] {
  const since = attemptStart(task);
  return since ? events.filter((e) => instant(e.created_at) >= since) : events;
}

/** When the present attempt began; an earlier one ended when the task was put back in the backlog. */
export function attemptStart(task: Pick<Task, 'retry_history'>): number {
  const retired = (task.retry_history ?? []).map((r) => instant(r.retired_at)).filter((at) => !Number.isNaN(at));
  return retired.length ? Math.max(...retired) : 0;
}
