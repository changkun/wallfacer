// Reads what an agent did, one event a line, into steps and an answer. The
// server tells it in the same form for every agent; the chat and the open task
// show it.

import type { AgentEvent, AgentToolCall } from '../api/types';
import { basename } from '../lib/paths';

/** A "turn" row stands between two turns of the agent. */
export type ActivityKind = 'tool' | 'tool_result' | 'thinking' | 'system' | 'text' | 'turn';

export interface ActivityRow {
  kind: ActivityKind;
  /** Short label (tool name, "Thinking", "error"). */
  label: string;
  /** What the step is about in one line. */
  summary?: string;
  /** The command, or the whole path of the file, where the summary is other words. */
  preview?: string;
  /** The file that the step is about, as the agent named it. */
  path?: string;
  /** All of it, where the summary is not. */
  detail?: string;
  /** Whether it is shown without a press, as an error is. */
  defaultOpen?: boolean;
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

function whole(input: unknown): string | undefined {
  if (input == null) return undefined;
  return typeof input === 'string' ? input || undefined : JSON.stringify(input, null, 2);
}

const shortened = (text: string) => ({ summary: truncate(text), detail: text.length > SUMMARY_MAX ? text : undefined });

/** An agent answers each comment that it was given below a line such as "--- comment 2". */
export const withCommentNames = (text: string) => text.replace(/^[ \t]*--- comment (\d+)[ \t]*:?[ \t]*$/gim, '\n**Comment $1**\n');

/** Reads the events while they arrive, each line once. */
export interface EventReader {
  push(chunk: string): void;
  finalize(): void;
  rows(): ActivityRow[];
  answer(): string;
}

function parse(line: string): AgentEvent | null {
  if (!line.startsWith('{')) return null;
  try {
    return JSON.parse(line) as AgentEvent;
  } catch {
    return null;
  }
}

/** onEvent gets each event too, for what is neither a step nor the answer. */
export function createEventReader(onEvent?: (event: AgentEvent) => void): EventReader {
  const rows: ActivityRow[] = [];
  const begun = new Set<string>(); // the tools that a row stands for already
  // What an agent says between two steps ("Let me check the specs…") is part of its work and
  // becomes a row at its place. What it says after the last step is the answer.
  let said = '';
  let result = ''; // of an agent that says nothing before its end
  let rest = '';

  const answer = () => said.trim() || result.trim();

  function add(row: ActivityRow) {
    if (said.trim()) rows.push({ kind: 'text', label: 'note', summary: said.trim() });
    said = '';
    rows.push(row);
  }

  function addTool(kind: AgentEvent['kind'], tool: AgentToolCall) {
    // Some agents report only the end of a tool.
    if (kind === 'tool_start' || !tool.id || !begun.has(tool.id)) {
      if (kind === 'tool_start' || tool.name) add({ kind: 'tool', label: tool.name || 'tool', ...use(tool.input), detail: whole(tool.input) });
      if (tool.id) begun.add(tool.id);
    }
    if (tool.error) add({ kind: 'tool_result', label: 'error', ...shortened(tool.error), defaultOpen: true });
  }

  function read(event: AgentEvent) {
    const text = withCommentNames(event.text ?? '');
    switch (event.kind) {
      case 'system_init':
        said = answer();
        result = '';
        begun.clear(); // the next turn may count its tools from the start again
        if (rows.length || said) add({ kind: 'turn', label: `Turn ${rows.filter((r) => r.kind === 'turn').length + 2}` });
        break;
      case 'assistant':
        if (text) said += (said.trim() ? '\n\n' : '') + text;
        break;
      case 'thinking':
        if (text.trim()) add({ kind: 'thinking', label: 'Thinking', ...shortened(text.trim()) });
        break;
      case 'tool_start':
      case 'tool_end':
        if (event.tool) addTool(event.kind, event.tool);
        break;
      case 'error': {
        const problem = shortened(text.trim() || event.subtype || 'The agent failed without saying why.');
        // Some agents report what went wrong when it does, and again when they end.
        const last = rows.at(-1);
        if (said.trim() || last?.kind !== 'system' || last.summary !== problem.summary) add({ kind: 'system', label: 'error', ...problem, defaultOpen: true });
        break;
      }
      case 'result':
        result = text || result;
        break;
    }
  }

  function take(line: string) {
    const event = parse(line.trim());
    if (!event) return;
    read(event);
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
    },
    rows: () => rows,
    answer,
  };
}
