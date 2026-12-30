// What has happened to a task, in sentences. The server keeps a list of events;
// this says what each one means to the person who reads the story of it.
import type { AttachedFile, MessageTopic, Sender, Task, TaskEvent, TaskRecord, TaskStatus } from '../../api/types';
import type { Asked } from '../../api/types.gen';
import { NOT_BEGUN, type Now } from '../../steps/events';
import { instant } from '../../lib/format';
import type { Tone } from '../../lib/labels';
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

const BY_ITSELF: Record<string, string> = {
  auto_promote: 'automation', auto_retry: 'automation', auto_test: 'automation', auto_submit: 'automation',
};

/** What a task was made from without anybody asking. */
const MADE_FROM: Record<string, string> = { issue: 'Created from an issue', error: 'Created from an error in production' };

function change({ from, to, trigger }: Data): { text: string; tone: Tone } | null {
  const by = BY_ITSELF[text(trigger)] ? ' by automation' : '';
  switch (to) {
    case 'in_progress':
      if (trigger === 'sync') return { text: 'Syncing with the base branch', tone: 'run' };
      if (from === 'committing') return { text: 'Not merged yet, the agent continues', tone: 'run' };
      if (trigger === 'feedback') return { text: 'Resumed with a message', tone: 'run' };
      if (trigger === 'auto_test') return { text: 'Test started by automation', tone: 'run' };
      return { text: from === 'backlog' ? `Started${by}` : `Resumed${by}`, tone: 'run' };
    case 'waiting':
      if (from === 'committing') return trigger === 'user' ? { text: 'Removed from the queue', tone: 'neutral' } : { text: 'Not merged', tone: 'warn' };
      return { text: 'Waiting', tone: 'warn' };
    case 'committing': return { text: `Merge started${by}`, tone: 'run' };
    case 'done': return { text: 'Done', tone: 'ok' };
    case 'failed': return { text: 'Failed', tone: 'err' };
    case 'cancelled': return { text: 'Cancelled', tone: 'pub' };
    case 'backlog':
      if (!from) return { text: MADE_FROM[text(trigger)] ?? 'Created', tone: 'neutral' };
      return { text: `Moved back to the backlog${by}`, tone: 'neutral' };
    default: return null;
  }
}

const ROUTINE: Record<string, string> = {
  'routine:created': 'Routine created',
  'routine:fired': 'Task started',
  'routine:triggered': 'Run manually',
  'routine:schedule_updated': 'Schedule changed',
  'routine:auto_disabled': 'Paused because its task was cancelled',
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
  test: 'Test report sent to the agent',
  conflict: 'Agent asked to resolve a conflict',
  check: 'Failed check sent to the agent',
  verdict: 'Findings sent to the agent',
  files: 'Agent told about tasks that change the same files',
  handover: 'Earlier work on the task sent to the agent',
  parts: 'Progress of the parts sent to the agent',
  plan: 'New instructions sent to the agent',
  restart: 'Agent told about the restart',
  merge: 'Merge problem sent to the agent',
};

/** The other task of a message, from which or to which it went. */
const taskOf = (side: Partial<Sender>): Entry['task'] => (side.task ? { id: side.task, name: senderName(side) } : undefined);

/** What was said to the agent. */
function received({ from, about, asks, answers }: Data): Pick<Entry, 'text' | 'task' | 'person'> {
  const sender = (from ?? {}) as Partial<Sender>;
  const task = taskOf(sender);
  if (task) return { task, text: asks ? 'Question from' : answers ? 'Answer from' : 'Message from' };
  if (sender.chat) return { text: `Message from the chat “${sender.name}”` };
  if (sender.kind !== 'wallfacer') return { text: 'Message to the agent', person: true };
  return { text: TOLD[text(about) as keyof typeof TOLD] ?? 'Message from Wallfacer' };
}

/** What the agent has written to another task. */
const sent = ({ to, asks, answers }: Data): Pick<Entry, 'text' | 'task'> => (
  { task: taskOf((to ?? {}) as Partial<Sender>), text: asks ? 'Question to' : answers ? 'Answer to' : 'Message to' });

/** An error as one sentence, and what a program has printed about it. */
function errorOf(d: Data): { sentence: string; output: string } {
  const [error, detail] = [text(d.error) || text(d.message), text(d.detail)];
  if (error.length > 200 || error.includes('\n')) return { sentence: 'Error', output: [error, detail].filter(Boolean).join('\n\n') };
  return { sentence: error || 'Error', output: detail };
}

/** All that is known about the last error. */
export function problemOf(events: TaskEvent[]): string {
  const last = events.findLast((e) => e.event_type === 'error');
  if (!last) return '';
  const { sentence, output } = errorOf(data(last));
  return [sentence === 'Error' ? '' : sentence, output].filter(Boolean).join('\n\n');
}

/** All the words of a message, those of the comments that went with it too, as the agent was given them. */
const wordsIn = ({ text: said, comments }: Data) => [text(said), ...((comments ?? []) as Asked[]).map((c) => c.words ?? '')].filter(Boolean).join('\n\n');

/** What has happened, the first thing first. What an agent did in a turn, and its answer, are not among it. */
export function entriesOf(events: TaskEvent[]): Entry[] {
  const entries: Entry[] = [];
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
          if (entries.at(-1)?.text === 'Resumed') entries.pop();
          if (entries.at(-1)?.text !== 'Test started by automation') add(e, 'Test started', 'run');
          break;
        }
        const said = ROUTINE[text(d.kind)] ?? (text(d.result) || text(d.message));
        if (said && !fromInside(e)) add(e, said);
        break;
      }
      case 'prompt_round': add(e, 'Prompt changed in a chat'); break;
      case 'prompt_round_revert': add(e, 'Prompt change undone'); break;
      // Turns and their answers are the steps, the other spans the timeline, and what a program
      // wrote to its error output is part of the log.
    }
  }
  return entries;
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
    return { what: phase === 'hook' ? `Running ${text(label)}` : 'Setting up the working copy', since: instant(span.created_at) };
  }
  return { ...NOT_BEGUN, since: instant((span ?? events[began]).created_at) };
}

/** What a task at work is at. Until its agent says something the output ends with the run before. */
export function nowOf({ status }: Pick<Task, 'status'>, events: TaskEvent[], last: Now): Now {
  if (status === 'committing') return { what: 'Committing the changes' };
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
