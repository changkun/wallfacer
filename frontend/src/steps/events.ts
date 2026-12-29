// Reads what an agent did, one event a line, into steps and an answer. The
// server tells it in the same form for every agent; the chat and the open task
// show it.

import type { AgentEvent, AgentToolCall } from '../api/types';
import { basename } from '../lib/paths';
import { plainText } from '../lib/plainText';
import type { ListedFile } from '../ui/FileList.vue';
import { inWords } from './words';

/** A "turn" row stands between two turns of the agent, or in its place the "message" that began the turn. A "problem" ends one. */
export type ActivityKind = 'tool' | 'thinking' | 'problem' | 'text' | 'turn' | 'message';

/** One thing that an agent did. A row that changes is replaced, never written to. */
export interface ActivityRow {
  kind: ActivityKind;
  /** Short label (tool name, "Thinking"). */
  label: string;
  /** What the step is about in one line; of a text, all of it. */
  summary?: string;
  /** The command, or the whole path of the file, where the summary is other words. */
  preview?: string;
  /** The file that the step is about, as the agent named it. */
  path?: string;
  /** All that was thought, where the summary is only its beginning. */
  detail?: string;
  /** What a tool was given, what it answered, and what went wrong with it. */
  input?: unknown;
  output?: string;
  error?: string;
  /** About how many tokens a thought took, of agents that tell. */
  tokens?: number;
  /** When it began and ended, in milliseconds since 1970, where the output has times. */
  from?: number;
  to?: number;
  /** It has not ended yet. */
  running?: boolean;
  /** The number of the turn that begins with it. */
  turn?: number;
  /** What came with a message. */
  files?: ListedFile[];
}

/** What an agent is at. */
export interface Now {
  /** In a few words: "Reading token.go", "Run the tests", "Thinking". */
  what: string;
  /** Since when, where the output has times. */
  since?: number;
  /** The step that goes on, which is among the rows too. */
  row?: ActivityRow;
}

const SUMMARY_MAX = 220;
const PREVIEW_MAX = 120;

/** Puts a text on one line and cuts it. */
export function truncate(s: string, n = SUMMARY_MAX): string {
  const line = s.replace(/\s+/g, ' ').trim();
  return line.length > n ? line.slice(0, n) + '…' : line;
}

const isText = (v: unknown): v is string => typeof v === 'string' && v.trim() !== '';

/**
 * What a tool is used for: in the words of the agent, by the name of the file, or by the command
 * or the words it looks for. The agents name these differently; for a tool of somebody else it is
 * the first value.
 */
function use(input: unknown): Pick<ActivityRow, 'summary' | 'preview' | 'path'> {
  if (isText(input)) return { summary: truncate(input) };
  if (input == null || typeof input !== 'object') return {};
  const of = input as Record<string, unknown>;
  const first = (...names: string[]) => names.map((name) => of[name]).find(isText);
  const path = first('file_path', 'filePath', 'path');
  const command = first('command', 'cmd', 'pattern', 'query', 'url');
  const words = first('description');
  if (words) return { summary: truncate(words), preview: command || path ? truncate(command ?? path!, PREVIEW_MAX) : undefined, path };
  // Whoever looks for something in a folder is about the words, not the folder.
  if (command) return { summary: truncate(command) };
  if (path) return { summary: basename(path), preview: path.includes('/') ? truncate(path, PREVIEW_MAX) : undefined, path };
  const value = Object.values(of).find((v) => isText(v) || typeof v === 'number' || typeof v === 'boolean');
  return { summary: truncate(value === undefined ? JSON.stringify(of) : String(value)) };
}

/** An agent answers each comment that it was given below a line such as "--- comment 2". */
export const withCommentNames = (text: string) => text.replace(/^[ \t]*--- comment (\d+)[ \t]*:?[ \t]*$/gim, '\n**Comment $1**\n');

/** Reads the events while they arrive, each line once. */
export interface EventReader {
  push(chunk: string): void;
  finalize(): void;
  rows(): ActivityRow[];
  answer(): string;
  now(): Now;
  /** The time from the first to the last event, where they have one. */
  took(): number | undefined;
}

function parse(line: string): AgentEvent | null {
  if (!line.startsWith('{')) return null;
  try {
    return JSON.parse(line) as AgentEvent;
  } catch {
    return null;
  }
}

/** Before an agent has said that it runs. */
export const NOT_BEGUN: Now = { what: 'Starting the agent' };

/** onEvent gets each event too, for what is neither a step nor the answer. */
export function createEventReader(onEvent?: (event: AgentEvent) => void): EventReader {
  const rows: ActivityRow[] = [];
  const tools = new Map<string, number>(); // the row of each tool that has begun
  // What an agent says between two steps ("Let me check the specs…") is part of its work and
  // becomes a row at its place. What it says after the last step is the answer.
  let said = '';
  let result = ''; // of an agent that says nothing before its end
  let rest = '';
  let state: 'new' | 'works' | 'over' = 'new';
  let first: number | undefined;
  let last: number | undefined;
  /** Since when it thinks, writes or ends, whichever it is. */
  let since: number | undefined;

  const answer = () => said.trim() || result.trim();

  function add(row: ActivityRow) {
    if (said.trim()) rows.push({ kind: 'text', label: 'note', summary: said.trim() });
    said = '';
    rows.push(row);
  }

  const change = (i: number, by: Partial<ActivityRow>) => { rows[i] = { ...rows[i], ...by }; };

  function readTool(kind: AgentEvent['kind'], tool: AgentToolCall, at?: number) {
    // Some agents report only the end of a tool.
    let i = kind === 'tool_start' ? undefined : tools.get(tool.id ?? '');
    if (i === undefined) {
      if (kind === 'tool_end' && !tool.name && !tool.error) return;
      add({ kind: 'tool', label: tool.name || 'Tool', ...use(tool.input), input: tool.input, from: at, running: kind === 'tool_start' || undefined });
      i = rows.length - 1;
      if (tool.id) tools.set(tool.id, i);
    }
    if (kind !== 'tool_end') return;
    // Some tell only now what the tool was given.
    if (tool.input != null) change(i, { ...use(tool.input), input: tool.input });
    change(i, { running: undefined, to: at, output: tool.output || undefined, error: tool.error || undefined });
  }

  /** While an agent thinks it tells how much so far, and at the end perhaps what. */
  function readThought({ text = '', tokens, at }: AgentEvent) {
    if (!text.trim() && !tokens) return;
    const whole = plainText(text);
    const done = text.trim() ? { summary: truncate(whole), detail: whole.length > SUMMARY_MAX ? text.trim() : undefined, running: undefined, to: at } : {};
    const i = rows.length - 1;
    if (!said.trim() && rows[i]?.kind === 'thinking' && rows[i].running) change(i, { ...done, tokens: tokens ?? rows[i].tokens });
    else add({ kind: 'thinking', label: 'Thinking', tokens, from: since ?? at, running: true, ...done });
  }

  /** What has no end of its own is over when something else begins. */
  function endThought(at?: number) {
    const i = rows.length - 1;
    if (rows[i]?.kind === 'thinking' && rows[i].running) change(i, { running: undefined, to: at });
  }

  function endAll(at?: number) {
    rows.forEach((r, i) => { if (r.running) change(i, { running: undefined, to: at }); });
  }

  function read(event: AgentEvent) {
    const text = withCommentNames(event.text ?? '');
    if (event.kind !== 'thinking') endThought(event.at);
    switch (event.kind) {
      case 'system_init':
        said = answer();
        result = '';
        endAll(event.at);
        tools.clear(); // the next turn may count its tools from the start again
        if (rows.length || said) add({ kind: 'turn', label: `Turn ${rows.filter((r) => r.kind === 'turn').length + 2}` });
        break;
      case 'assistant':
        if (text) said += (said.trim() ? '\n\n' : '') + text;
        break;
      case 'thinking':
        readThought(event);
        break;
      case 'tool_start':
      case 'tool_end':
        if (event.tool) readTool(event.kind, event.tool, event.at);
        break;
      case 'error': {
        const problem = text.trim() || event.subtype || 'The agent failed without an error message.';
        // Some agents report what went wrong when it does, and again when they end.
        const before = rows.at(-1);
        if (said.trim() || before?.kind !== 'problem' || before.error !== problem) add({ kind: 'problem', label: 'Error', error: problem });
        endAll(event.at);
        break;
      }
      case 'result':
        result = text || result;
        endAll(event.at);
        break;
      default:
        return;
    }
    state = event.kind === 'result' || event.kind === 'error' ? 'over' : 'works';
  }

  const running = () => rows.findLast((r) => r.running);

  function now(): Now {
    if (state === 'new') return NOT_BEGUN;
    if (state === 'over') return { what: 'Finishing', since };
    const row = running();
    if (row?.kind === 'tool') return { what: inWords(row), since: row.from, row };
    if (row) return { what: 'Thinking', since: row.from, row };
    return { what: said.trim() ? 'Writing' : 'Thinking', since };
  }

  function take(line: string) {
    const event = parse(line.trim());
    if (!event) return;
    const before = now().what;
    read(event);
    first ??= event.at;
    last = event.at ?? last;
    if (now().what !== before || event.kind === 'tool_end') since = event.at;
    onEvent?.(event);
  }

  return {
    push(chunk) {
      const lines = (rest + chunk).split('\n');
      rest = lines.pop()!;
      lines.forEach(take);
    },
    finalize() {
      take(rest);
      rest = '';
      endAll(last);
    },
    rows: () => rows,
    answer,
    now,
    took: () => (first !== undefined && last !== undefined ? last - first : undefined),
  };
}
