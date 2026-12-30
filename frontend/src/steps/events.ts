// Reads what an agent did, one event a line, into steps and an answer. The
// server tells it in the same form for every agent; the chat and the open task
// show it.

import type { AgentEvent, AgentToolCall, AgentUsage } from '../api/types';
import { fromServer, t, tn } from '../i18n';
import { basename } from '../lib/paths';
import { plainText } from '../lib/plainText';
import { reviewInWords } from './reviewer';
import { inWords } from './words';

/** A "turn" row stands between two turns of the agent. A "problem" ends one. */
export type ActivityKind = 'tool' | 'thinking' | 'problem' | 'text' | 'turn';

/** One thing that an agent did. A row that changes is replaced, never written to. */
export interface ActivityRow {
  kind: ActivityKind;
  /** Short label (tool name, "Thinking"). */
  label: string;
  /** What the step is about in one line; of a text, all of it. */
  summary?: string;
  /** The summary is only how many things the tool was given. */
  counted?: boolean;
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
  /** What a helper did that the tool has started. The agent can go on meanwhile. */
  within?: ActivityRow[];
  /** About how many tokens a thought took, of agents that tell. */
  tokens?: number;
  /** When it began and ended, in milliseconds since 1970, where the output has times. */
  from?: number;
  to?: number;
  /** It has not ended yet. */
  running?: boolean;
}

/** What an agent is at. */
export interface Now {
  /** In a few words: "Reading token.go", "Run the tests", "Thinking", "3 agents at work". */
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

export const isText = (v: unknown): v is string => typeof v === 'string' && v.trim() !== '';

/** The input of a tool. Some agents hand over data as a text. */
function given(input: unknown): unknown {
  if (!isText(input) || !/^\s*[[{]/.test(input)) return input;
  try {
    return JSON.parse(input);
  } catch {
    return input;
  }
}

/** What a list is about: the one thing in it, or how many there are. */
function useOfList(list: unknown[]): Pick<ActivityRow, 'summary' | 'counted'> {
  const [only] = list;
  const text = list.length === 1 ? [only, ...Object.values(only ?? {})].find(isText) : undefined;
  return text ? { summary: truncate(text) } : { summary: tn(list.length, '{0} item', '{0} items'), counted: true };
}

/**
 * What a tool is used for: in the words of the agent, by the name of the file, or by the command
 * or the words it looks for. The agents name these differently; for a tool of somebody else it is
 * the first value. What has none, such as options in groups, is only in the opened step.
 */
function use(tool: unknown): Pick<ActivityRow, 'summary' | 'counted' | 'preview' | 'path'> {
  const input = given(tool);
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
  if (value !== undefined) return { summary: truncate(String(value)) };
  const list = Object.values(of).find((v): v is unknown[] => Array.isArray(v) && v.length > 0);
  return list ? useOfList(list) : {};
}

/** An agent answers each comment that it was given below a line such as "--- comment 2". */
export const withCommentNames = (text: string) => text.replace(/^[ \t]*--- comment (\d+)[ \t]*:?[ \t]*$/gim, (_, n: string) => `\n**${t('Comment {0}', n)}**\n`);

/** The tools with which an agent starts another one, by the names that they have in every program. */
const STARTS_AGENTS = new Set(['Agent', 'Task']);

/** Reads the events while they arrive, each line once. */
export interface EventReader {
  push(chunk: string): void;
  read(event: AgentEvent): void;
  finalize(): void;
  rows(): ActivityRow[];
  answer(): string;
  now(): Now;
  /** How many tokens the agent has read for the first time and written, as far as its program has told. */
  used(): number;
}

function parse(line: string): AgentEvent | null {
  if (!line.startsWith('{')) return null;
  try {
    return JSON.parse(line) as AgentEvent;
  } catch {
    return null;
  }
}

/** What an agent reads again with each request comes from the cache at a tenth of the price. It would be nearly all of the number. */
const tokensOf = (u: AgentUsage) => (u.input_tokens ?? 0) + (u.cache_creation_tokens ?? 0) + (u.output_tokens ?? 0);

/** Before an agent has said that it runs. */
export const NOT_BEGUN: Now = { what: t('Starting the agent') };

/** onEvent gets each event too, for what is neither a step nor the answer. */
export function createEventReader(onEvent?: (event: AgentEvent) => void): EventReader {
  const rows: ActivityRow[] = [];
  const tools = new Map<string, number>(); // the row of each tool that has begun
  const helpers = new Map<string, EventReader>(); // what each tool has started
  // What an agent says between two steps ("Let me check the specs…") is part of its work and
  // becomes a row at its place. What it says after the last step is the answer.
  let said = '';
  let saidAt: number | undefined;
  let result = ''; // of an agent that says nothing before its end
  let rest = '';
  let state: 'new' | 'works' | 'over' = 'new';
  let last: number | undefined;
  /** Of the run that goes on, and of those before it in the same output. */
  let used = 0;
  let usedBefore = 0;
  /** Since when it thinks, writes or ends, whichever it is. */
  let since: number | undefined;

  const answer = () => said.trim() || result.trim();

  function add(row: ActivityRow) {
    if (said.trim()) rows.push({ kind: 'text', label: 'note', summary: said.trim(), from: saidAt });
    said = '';
    rows.push(row);
  }

  const change = (i: number, by: Partial<ActivityRow>) => { rows[i] = { ...rows[i], ...by }; };

  function readTool(kind: AgentEvent['kind'], tool: AgentToolCall, at?: number) {
    // Some agents report only the end of a tool.
    let i = kind === 'tool_start' ? undefined : tools.get(tool.id ?? '');
    if (i === undefined) {
      if (kind === 'tool_end' && !tool.name && !tool.error) return;
      add({
        kind: 'tool', label: tool.name || t('Tool'), ...use(tool.input), input: tool.input, from: at, running: kind === 'tool_start' || undefined,
        within: STARTS_AGENTS.has(tool.name ?? '') ? [] : undefined,
      });
      i = rows.length - 1;
      if (tool.id) tools.set(tool.id, i);
    }
    if (kind !== 'tool_end') return;
    // Some tell only now what the tool was given.
    if (tool.input != null) change(i, { ...use(tool.input), input: tool.input });
    change(i, { running: undefined, to: at, output: tool.output || undefined, error: tool.error || undefined });
    endHelper(tool.id);
  }

  /** What a helper does belongs to the step that has started it. A helper of a helper is only a step. */
  function readHelper({ helper = '', ...event }: AgentEvent) {
    const i = tools.get(helper);
    if (i === undefined) return;
    if (!helpers.has(helper)) helpers.set(helper, createEventReader());
    const reader = helpers.get(helper)!;
    reader.read(event);
    change(i, { within: [...reader.rows()] });
  }

  function endHelper(tool = '') {
    const reader = helpers.get(tool);
    if (!reader) return;
    reader.finalize();
    change(tools.get(tool)!, { within: [...reader.rows()] });
  }

  /** While an agent thinks it tells how much so far, and at the end perhaps what. */
  function readThought({ text = '', tokens, at }: AgentEvent) {
    if (!text.trim() && !tokens) return;
    const whole = plainText(text);
    const done = text.trim() ? { summary: truncate(whole), detail: whole.length > SUMMARY_MAX ? text.trim() : undefined, running: undefined, to: at } : {};
    const i = rows.length - 1;
    if (!said.trim() && rows[i]?.kind === 'thinking' && rows[i].running) change(i, { ...done, tokens: tokens ?? rows[i].tokens });
    else add({ kind: 'thinking', label: t('Thinking'), tokens, from: since ?? at, running: true, ...done });
  }

  /** What has no end of its own is over when something else begins. */
  function endThought(at?: number) {
    const i = rows.length - 1;
    if (rows[i]?.kind === 'thinking' && rows[i].running) change(i, { running: undefined, to: at });
  }

  function endAll(at?: number) {
    rows.forEach((r, i) => { if (r.running) change(i, { running: undefined, to: at }); });
    [...helpers.keys()].forEach(endHelper);
  }

  function understand(event: AgentEvent) {
    if (event.helper) { readHelper(event); return; }
    // Each event about the use has all of the run so far, and the end of a run has the final sum.
    if (event.usage) used = tokensOf(event.usage) || used;
    if (event.kind === 'used') return;
    const text = reviewInWords(withCommentNames(event.text ?? ''));
    if (event.kind !== 'thinking') endThought(event.at);
    switch (event.kind) {
      case 'system_init':
        said = answer();
        result = '';
        usedBefore += used;
        used = 0;
        endAll(event.at);
        tools.clear(); // the next turn may count its tools from the start again
        helpers.clear();
        if (rows.length || said) add({ kind: 'turn', label: t('Turn {0}', rows.filter((r) => r.kind === 'turn').length + 2) });
        break;
      case 'assistant':
        if (text && !said.trim()) saidAt = event.at;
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
        const problem = fromServer(text.trim()) || event.subtype || t('The agent failed without an error message.');
        // Some agents report what went wrong when it does, and again when they end.
        const before = rows.at(-1);
        if (said.trim() || before?.kind !== 'problem' || before.error !== problem) add({ kind: 'problem', label: t('Error'), error: problem });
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

  const running = () => rows.findLast((r) => r.running && !r.within);
  const agents = () => rows.filter((r) => r.running && r.within);

  function now(): Now {
    if (state === 'new') return NOT_BEGUN;
    if (state === 'over') return { what: t('Finishing'), since };
    const row = running();
    if (row?.kind === 'tool') return { what: inWords(row), since: row.from, row };
    if (row) return { what: t('Thinking'), since: row.from, row };
    const [first, ...others] = agents();
    if (first) return { what: others.length ? t('{0} agents at work', others.length + 1) : inWords(first), since: first.from };
    return { what: said.trim() ? t('Writing') : t('Thinking'), since };
  }

  function read(event: AgentEvent) {
    const before = now().what;
    understand(event);
    last = event.at ?? last;
    if (now().what !== before || event.kind === 'tool_end') since = event.at;
    onEvent?.(event);
  }

  function take(line: string) {
    const event = parse(line.trim());
    if (event) read(event);
  }

  return {
    read,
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
    used: () => usedBefore + used,
  };
}
