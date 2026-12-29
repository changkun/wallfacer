// What has happened to a task, in sentences. The server keeps a list of events;
// this says what each one means to the person who reads the history.
import type { AttachedFile, MessageTopic, Sender, Task, TaskEvent } from '../../api/types';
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
  /** What was said, in full: an answer, a message, the reason of a failure. */
  body?: string;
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
      if (from === 'committing') return trigger === 'user' ? { text: 'Removed from the queue', tone: 'neutral' } : { text: 'Not merged, waiting for you', tone: 'warn' };
      return { text: 'Waiting for you', tone: 'warn' };
    case 'committing': return { text: `Merge started${by}`, tone: 'run' };
    case 'done': return { text: 'Done', tone: 'ok' };
    case 'failed': return { text: 'Failed', tone: 'err' };
    case 'cancelled': return { text: 'Cancelled', tone: 'pub' };
    case 'backlog':
      if (!from) return { text: 'Created', tone: 'neutral' };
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
const isTest = (label: unknown) => text(label).startsWith('test_');

/** Tasks of the versions up to 0.8 have each word of the agents that ran inside the server on record. */
const fromInside = (e: TaskEvent) => data(e).source === 'agentgraph';

/** Messages that ask for no work: what keeps it from being merged, and what another task wants to know. */
const startsAside = ({ about, aside }: Data) => about === 'conflict' || about === 'check' || !!aside;
/** What goes with them and asks for nothing. */
const isAside = (message: Data) => startsAside(message) || message.about === 'files';

/** The answers in the order they were given. */
export function answersOf(events: TaskEvent[]): Answer[] {
  const answers: Answer[] = [];
  let test = false;
  let given: Data[] = [];
  for (const e of events) {
    const d = data(e);
    if (isTurn(e)) test = isTest(d.label);
    if (e.event_type === 'message') given.push(d);
    if (e.event_type === 'state_change' && d.from === 'in_progress') given = [];
    if (e.event_type !== 'output' || fromInside(e) || !text(d.result)) continue;
    answers.push({ id: e.id, at: e.created_at, text: text(d.result), test, aside: given.some(startsAside) && given.every(isAside), cut: d.stop_reason === 'max_tokens' || d.stop_reason === 'pause_turn' });
  }
  return answers;
}

/** What the agent has said last about the work itself. */
export const resultOf = (events: TaskEvent[]): Answer | undefined => answersOf(events).findLast((a) => !a.test && !a.aside);

/** What Wallfacer itself has told the agent. */
const TOLD: Record<MessageTopic, string> = {
  test: 'Test report sent to the agent',
  conflict: 'Agent asked to resolve a conflict',
  check: 'Failed check sent to the agent',
  verdict: 'Findings sent to the agent',
  files: 'Agent told about tasks that change the same files',
  handover: 'Earlier work on the task sent to the agent',
};

/** The other task of a message, from which or to which it went. */
const taskOf = (side: Partial<Sender>): Entry['task'] => (side.task ? { id: side.task, name: senderName(side) } : undefined);

/** What was said to the agent. */
export function received({ from, about, asks, answers }: Data): Pick<Entry, 'text' | 'task'> {
  const sender = (from ?? {}) as Partial<Sender>;
  const task = taskOf(sender);
  if (task) return { task, text: asks ? 'Question from' : answers ? 'Answer from' : 'Message from' };
  if (sender.kind !== 'wallfacer') return { text: 'Message to the agent' };
  return { text: TOLD[text(about) as MessageTopic] ?? 'Message from Wallfacer' };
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
export const wordsIn = ({ text: said, comments }: Data) => [text(said), ...((comments ?? []) as Asked[]).map((c) => c.words ?? '')].filter(Boolean).join('\n\n');

/** The history, the latest entry first. */
export function entriesOf(events: TaskEvent[]): Entry[] {
  const tests = new Set(answersOf(events).filter((a) => a.test).map((a) => a.id));
  const entries: Entry[] = [];
  const add = (e: TaskEvent, sentence: string, tone: Tone = 'neutral', body = '', { task, files, printed }: Pick<Entry, 'task' | 'files' | 'printed'> = {}) => {
    const last = entries.at(-1);
    // A watcher may report the same thing again and again.
    if (last && !files && last.text === sentence && (last.body ?? '') === body && last.task?.id === task?.id) { last.at = e.created_at; return; }
    entries.push({ id: e.id, at: e.created_at, text: sentence, task, tone, body: body || undefined, files, ...(printed && { printed }) });
  };
  const given = new Set<string>();
  for (const e of events) {
    const d = data(e);
    switch (e.event_type) {
      case 'state_change': {
        const said = change(d);
        if (said) add(e, said.text, said.tone);
        break;
      }
      case 'output':
        if (!fromInside(e) && text(d.result)) add(e, tests.has(e.id) ? 'Test agent answered' : 'Agent answered', 'neutral', text(d.result));
        break;
      case 'message':
      case 'letter': {
        // One that was not answered when an agent or the server stopped is given again.
        const again = given.has(text(d.id));
        given.add(text(d.id));
        const said = e.event_type === 'letter' ? sent(d) : received(d);
        if (!again) add(e, said.text, 'neutral', wordsIn(d), { task: said.task, files: d.files as AttachedFile[] | undefined });
        break;
      }
      case 'error': {
        const { sentence, output } = errorOf(d);
        add(e, sentence, 'err', output, { printed: !!output });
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
      // Spans are drawn as the timeline, and what a program wrote to its error
      // output is part of the log.
    }
  }
  return entries.reverse();
}

/** When the agent began what it is doing now, or NaN. */
export function runStart(events: TaskEvent[]): number {
  const start = events.findLast((e) => e.event_type === 'state_change' && data(e).to === 'in_progress');
  return instant(start?.created_at);
}

/** What goes on before the agent of a run has said anything. */
export function startOf(events: TaskEvent[]): Now {
  const began = events.findLastIndex((e) => e.event_type === 'state_change' && data(e).to === 'in_progress');
  if (began < 0) return NOT_BEGUN;
  const span = events.slice(began).findLast((e) => (e.event_type === 'span_start' || e.event_type === 'span_end') && data(e).phase === 'worktree_setup');
  if (span?.event_type === 'span_start') return { what: 'Setting up the working copy', since: instant(span.created_at) };
  return { ...NOT_BEGUN, since: instant((span ?? events[began]).created_at) };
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
