// Reads what Claude Code prints while it works, one JSON object a line, into
// steps and an answer. The chat and the open task show them.

import { basename } from '../lib/paths';

/** A "turn" row stands between two turns of the agent. */
export type ActivityKind = 'tool' | 'tool_result' | 'thinking' | 'system' | 'text' | 'turn';

export interface ActivityRow {
  kind: ActivityKind;
  /** Short label (tool name, "thinking", "Error"). */
  label: string;
  /** One-line summary of inputs / first line of body. */
  summary?: string;
  /** A compact, secondary preview of the raw call (e.g. the bash command or
   *  full file path) shown under the friendly title — helps skim what's
   *  actually running without expanding the full detail. */
  preview?: string;
  /** Optional full body, only set when summary alone is truncated. */
  detail?: string;
  /** True for entries that should default to expanded (errors). */
  defaultOpen?: boolean;
}

interface ContentBlock {
  type?: string;
  name?: string;
  input?: Record<string, unknown>;
  text?: string;
  thinking?: string;
  content?: string | { text?: string }[];
  is_error?: boolean;
  tool_use_id?: string;
}

export interface Frame {
  type?: string;
  subtype?: string;
  /** Session-primary model, carried top-level on the system/init line
   *  (e.g. "claude-opus-4-8[1m]"). */
  model?: string;
  message?: { model?: string; content?: ContentBlock[] };
  is_error?: boolean;
  result?: string;
}

// frameModel returns the model a frame reports, or '' when it reports none.
// The system/init line carries the session-primary model top-level; an
// assistant line carries the per-turn model nested under message.model.
export function frameModel(frame: Frame): string {
  if (frame.type === 'system' && frame.model) return frame.model;
  if (frame.type === 'assistant' && frame.message?.model) return frame.message.model;
  return '';
}

export const MAX_SUMMARY = 220;

/** Collapse whitespace to one line and cap the length with an ellipsis. */
export function truncate(s: string, n = MAX_SUMMARY): string {
  if (!s) return '';
  const oneline = s.replace(/\s+/g, ' ').trim();
  return oneline.length > n ? oneline.slice(0, n) + '…' : oneline;
}

// A short, human-readable title for a tool call — Codex-style ("Open deck
// preview", "auth-by-default.md") rather than a raw "key: value" dump. Prefers
// the agent's own description, then a file's name, then the command or first
// signal. No "key:" prefix: the tool name already labels the step.
function summariseToolInput(input: Record<string, unknown> | undefined): string {
  if (!input) return '';
  if (typeof input.description === 'string' && input.description.trim()) {
    return truncate(input.description);
  }
  for (const k of ['file_path', 'path']) {
    if (typeof input[k] === 'string') return basename(String(input[k]));
  }
  for (const k of ['command', 'pattern', 'query', 'url']) {
    if (typeof input[k] === 'string') return truncate(String(input[k]));
  }
  for (const [, v] of Object.entries(input)) {
    if (typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean') {
      return truncate(String(v));
    }
  }
  return truncate(JSON.stringify(input));
}

const PREVIEW_MAX = 120;

// toolPreview returns a compact view of the raw call to show under the friendly
// title — the bash command (when a description already titles the step) or a
// file's full path (when the title is just its basename). Returns undefined
// when the title already conveys the raw input (e.g. a bare command or pattern),
// to avoid a redundant duplicate line.
function toolPreview(input: Record<string, unknown> | undefined): string | undefined {
  if (!input) return undefined;
  const hasDescription = typeof input.description === 'string' && input.description.trim() !== '';
  if (hasDescription && typeof input.command === 'string') {
    return truncate(input.command, PREVIEW_MAX);
  }
  for (const k of ['file_path', 'path']) {
    if (typeof input[k] === 'string') {
      const full = String(input[k]);
      return full.includes('/') ? truncate(full, PREVIEW_MAX) : undefined;
    }
  }
  return undefined;
}

function toolResultText(block: ContentBlock): string {
  if (typeof block.content === 'string') return block.content;
  if (Array.isArray(block.content)) {
    return block.content.map(c => c.text ?? '').filter(Boolean).join('');
  }
  return '';
}

// What an agent says between two steps ("Let me check the specs…") is part of
// its work and becomes a row at its place. What it says after the last step is
// the answer.

export interface TurnAccumulator {
  rows: ActivityRow[];
  /** Narration seen since the last flushed step — becomes the answer if no
   *  further step arrives. */
  pending: string;
}

function flushPending(acc: TurnAccumulator): void {
  const t = acc.pending.trim();
  if (t) acc.rows.push({ kind: 'text', label: 'note', summary: t });
  acc.pending = '';
}

/** Begins another turn after the first, whose answer thereby becomes a row. */
export function nextTurn(acc: TurnAccumulator): void {
  if (!acc.rows.length && !acc.pending.trim()) return;
  flushPending(acc);
  acc.rows.push({ kind: 'turn', label: `Turn ${acc.rows.filter((r) => r.kind === 'turn').length + 2}` });
}

/** Adds one line of the output. */
export function accumulateFrame(frame: Frame, acc: TurnAccumulator): void {
  if (frame.type === 'system' && frame.subtype === 'init') {
    nextTurn(acc);
  } else if (frame.type === 'assistant') {
    for (const block of frame.message?.content ?? []) {
      if (block.type === 'text') {
        // Each block is a paragraph of its own.
        acc.pending += (acc.pending.trim() && block.text ? '\n\n' : '') + (block.text ?? '');
      } else if (block.type === 'thinking') {
        const text = block.thinking ?? '';
        if (text.trim()) {
          flushPending(acc);
          acc.rows.push({
            kind: 'thinking',
            label: 'Thinking',
            summary: truncate(text),
            detail: text.length > MAX_SUMMARY ? text : undefined,
          });
        }
      } else if (block.type === 'tool_use') {
        flushPending(acc);
        acc.rows.push({
          kind: 'tool',
          label: block.name ?? 'tool',
          summary: summariseToolInput(block.input),
          preview: toolPreview(block.input),
          detail: block.input ? JSON.stringify(block.input, null, 2) : undefined,
        });
      }
    }
  } else if (frame.type === 'result') {
    if (frame.is_error && frame.result?.trim()) {
      flushPending(acc);
      acc.rows.push({
        kind: 'system',
        label: 'error',
        summary: truncate(frame.result),
        detail: frame.result.length > MAX_SUMMARY ? frame.result : undefined,
        defaultOpen: true,
      });
    }
  } else if (frame.type === 'user') {
    for (const block of frame.message?.content ?? []) {
      if (block.type === 'tool_result' && block.is_error) {
        const text = toolResultText(block);
        flushPending(acc);
        acc.rows.push({
          kind: 'tool_result',
          label: 'error',
          summary: truncate(text),
          detail: text.length > MAX_SUMMARY ? text : undefined,
          defaultOpen: true,
        });
      }
    }
  }
}

export interface ParsedTurn {
  /** Trajectory: steps and any narration between them, in order. */
  rows: ActivityRow[];
  /** Trailing narration — the conclusion, rendered as the answer. */
  answer: string;
}

/** One-shot timeline parse over a full raw_output buffer. */
export function parseTurn(raw: string): ParsedTurn {
  const acc: TurnAccumulator = { rows: [], pending: '' };
  for (const line of raw.split('\n')) {
    const frame = parseFrameLine(line);
    if (frame) accumulateFrame(frame, acc);
  }
  return { rows: acc.rows, answer: acc.pending.trim() };
}

// parseLine trims and JSON-parses one NDJSON line into a Frame, or null when
// the line is blank, not a JSON object, or malformed. Shared by the one-shot
// parsers and the incremental stream parser so they skip identical lines.
export function parseFrameLine(line: string): Frame | null {
  const trimmed = line.trim();
  if (!trimmed || trimmed[0] !== '{') return null;
  try {
    return JSON.parse(trimmed) as Frame;
  } catch {
    return null;
  }
}

/** Reads the output while it arrives, each line once. */
export interface OutputReader {
  push(chunk: string): void;
  finalize(): void;
  rows(): ActivityRow[];
  answer(): string;
}

export function createTurnParser(): OutputReader {
  const acc: TurnAccumulator = { rows: [], pending: '' };
  let buf = '';
  const consume = (line: string) => {
    const frame = parseFrameLine(line);
    if (frame) accumulateFrame(frame, acc);
  };
  return {
    push(chunk: string) {
      buf += chunk;
      let nl = buf.indexOf('\n');
      while (nl !== -1) {
        consume(buf.slice(0, nl));
        buf = buf.slice(nl + 1);
        nl = buf.indexOf('\n');
      }
    },
    finalize() {
      if (buf) {
        consume(buf);
        buf = '';
      }
    },
    rows() {
      return acc.rows;
    },
    answer() {
      return acc.pending.trim();
    },
  };
}
