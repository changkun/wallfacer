// Reads what an agent does while it answers one message: its steps, the
// answer, what it cost and why it failed. The events that arrive and the ones
// that the server has kept are read the same way.
import type { AgentUsage } from '../api/types';
import { createEventReader, type ActivityRow } from '../steps/events';

export interface Usage {
  /** Input that was not in the cache. */
  input: number;
  output: number;
  cacheRead: number;
  cacheWrite: number;
  cost: number;
}

export interface Failure {
  /** What the server or the agent says about it. */
  text: string;
  /** The cause in the words of the system, when the server names one. */
  detail: string;
  /** Whether the agent never began, which is a matter of the settings. */
  notStarted: boolean;
}

export interface Turn {
  steps: ActivityRow[];
  answer: string;
  failure: Failure | null;
  usage: Usage | null;
  /** The model that the agent was started with, and the one that wrote the last words. */
  startedWith: string;
  model: string;
  /** Whether the agent has ended. */
  complete: boolean;
}

export const nothingYet = (): Turn => ({ steps: [], answer: '', failure: null, usage: null, startedWith: '', model: '', complete: false });

const OPEN = '<task-prompt>';
const CLOSE = '</task-prompt>';

/**
 * In a chat about a task the agent puts a new prompt between two lines that are
 * meant for the server, which keeps the answer without them. While it arrives
 * the second one may still be missing.
 */
export function withoutPromptMarks(text: string): string {
  const lines = text.split('\n').map((l) => l.trim());
  const open = lines.lastIndexOf(OPEN);
  if (open < 0) return text;
  const close = lines.indexOf(CLOSE, open);
  const all = text.split('\n');
  const parts = close < 0 ? [all.slice(0, open), all.slice(open + 1)] : [all.slice(0, open), all.slice(open + 1, close), all.slice(close + 1)];
  return parts.map((p) => p.join('\n').trim()).filter(Boolean).join('\n\n');
}

function usageOf(u?: AgentUsage): Usage | null {
  const usage = {
    input: u?.input_tokens ?? 0,
    output: u?.output_tokens ?? 0,
    cacheRead: u?.cache_read_tokens ?? 0,
    cacheWrite: u?.cache_creation_tokens ?? 0,
    cost: u?.cost_usd ?? 0,
  };
  return Object.values(usage).some((n) => n > 0) ? usage : null;
}

export interface TurnReader {
  push: (chunk: string) => void;
  end: () => void;
  read: () => Turn;
}

export function createTurnReader(): TurnReader {
  let failure: Failure | null = null;
  let usage: Usage | null = null;
  let startedWith = '';
  let model = '';
  let complete = false;

  const events = createEventReader((event) => {
    // The server asks a second time when the agent has forgotten the chat.
    if (event.kind === 'system_init') {
      startedWith ||= event.model ?? '';
      complete = false;
      failure = null;
    }
    if (event.kind === 'assistant') model = event.model || model;
    if (event.kind !== 'result' && event.kind !== 'error') return;
    complete = true;
    usage = usageOf(event.usage) ?? usage;
    // What went wrong on the way to a result does not matter any more.
    failure = event.kind === 'result' ? null
      : { text: event.text?.trim() ?? '', detail: event.detail?.trim() ?? '', notStarted: event.code === 'agent_launch_failed' };
  });

  return {
    push: events.push,
    end: events.finalize,
    read: () => ({
      // The failure is told on its own, and is no step.
      steps: events.rows().filter((r) => r.kind !== 'system'),
      answer: withoutPromptMarks(events.answer()),
      failure, usage, startedWith, model, complete,
    }),
  };
}

export function readTurn(lines: string): Turn {
  const reader = createTurnReader();
  reader.push(lines);
  reader.end();
  return reader.read();
}

export interface UsageSum extends Usage {
  answers: number;
  /** The part of the input that came from the cache, between 0 and 1. */
  cached: number;
}

export function sumUsage(turns: (Usage | null)[]): UsageSum {
  const sum: UsageSum = { input: 0, output: 0, cacheRead: 0, cacheWrite: 0, cost: 0, answers: 0, cached: 0 };
  for (const u of turns) {
    if (!u) continue;
    sum.input += u.input;
    sum.output += u.output;
    sum.cacheRead += u.cacheRead;
    sum.cacheWrite += u.cacheWrite;
    sum.cost += u.cost;
    sum.answers++;
  }
  const read = sum.input + sum.cacheRead;
  sum.cached = read ? sum.cacheRead / read : 0;
  return sum;
}

const DOING: Record<string, string> = {
  Read: 'Reading', Write: 'Writing', Edit: 'Editing', MultiEdit: 'Editing', NotebookEdit: 'Editing',
  Glob: 'Looking for', Grep: 'Searching for', LS: 'Listing', WebFetch: 'Reading', WebSearch: 'Searching the web for',
};

/** What the agent does now, in one line: "Reading token.go", "Run the tests". */
export function doing(turn: Turn, starting: string): string {
  if (turn.answer) return 'Writing the answer';
  const step = turn.steps.at(-1);
  if (!step) return starting;
  if (step.kind === 'thinking') return 'Thinking';
  if (step.kind !== 'tool') return 'Working';
  // What is not a sentence or a name is the raw input.
  const about = step.summary && !/^[[{]/.test(step.summary) ? step.summary : '';
  if (!about) return `Using ${step.label}`;
  return DOING[step.label] ? `${DOING[step.label]} ${about}` : about;
}

const NAMED = 4;

/** "6 steps: Read ×3, Edit, Bash", for steps that are folded away. */
export function stepsInShort(steps: ActivityRow[]): string {
  const work = steps.filter((r) => r.kind === 'tool' || r.kind === 'thinking');
  const tools = new Map<string, number>();
  for (const r of work) if (r.kind === 'tool') tools.set(r.label, (tools.get(r.label) ?? 0) + 1);
  const names = [...tools].map(([name, n]) => (n > 1 ? `${name} ×${n}` : name));
  const shown = names.length > NAMED ? [...names.slice(0, NAMED), '…'] : names;
  const n = work.length || steps.length;
  return `${n} ${n === 1 ? 'step' : 'steps'}${shown.length ? `: ${shown.join(', ')}` : ''}`;
}
