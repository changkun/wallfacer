// Reads the output of the other agents. Each has a format of its own, which the
// server turns into one (GET /api/tasks/{id}/logs?format=normalized); this makes
// the same steps and answer of it as claudeOutput.ts.

import { basename } from '../lib/paths';
import { MAX_SUMMARY, nextTurn, truncate, type OutputReader, type TurnAccumulator } from './claudeOutput';

/** What is read of the server's normalizedEvent. */
interface NormalizedEvent {
  kind: string;
  text?: string;
  subtype?: string;
  tool?: {
    id?: string;
    name?: string;
    input?: unknown;
    output?: unknown;
    error?: string;
  };
}

function pretty(v: unknown): string {
  if (v == null) return '';
  if (typeof v === 'string') return v;
  try {
    return JSON.stringify(v, null, 2);
  } catch {
    return String(v);
  }
}

// What a tool is used for in one line, from the names that the agents commonly
// give to it; '' when there is none.
function toolSummary(input: unknown): string {
  if (input == null) return '';
  if (typeof input === 'string') return truncate(input);
  if (typeof input !== 'object') return '';
  const obj = input as Record<string, unknown>;
  for (const k of ['command', 'cmd', 'query', 'pattern', 'description']) {
    if (typeof obj[k] === 'string' && obj[k]) return truncate(obj[k] as string);
  }
  for (const k of ['file_path', 'filePath', 'path']) {
    if (typeof obj[k] === 'string' && obj[k]) return basename(obj[k] as string);
  }
  return '';
}

const row = (text: string) => ({ summary: truncate(text), detail: text.length > MAX_SUMMARY ? text : undefined });

export function createNormalizedParser(): OutputReader {
  const acc: TurnAccumulator = { rows: [], pending: '' };
  const begun = new Set<string>(); // the tools that a row stands for already
  let result = ''; // of an agent that gives its answer only at the end
  let rest = '';

  const flush = () => {
    const said = acc.pending.trim();
    if (said) acc.rows.push({ kind: 'text', label: 'note', summary: said });
    acc.pending = '';
  };
  const problem = (kind: 'tool_result' | 'system', text: string) => {
    flush();
    acc.rows.push({ kind, label: 'error', ...row(text), defaultOpen: true });
  };

  function read(line: string) {
    if (!line.trim().startsWith('{')) return;
    let event: NormalizedEvent;
    try { event = JSON.parse(line) as NormalizedEvent; } catch { return; }
    const { kind, text = '', tool } = event;
    switch (kind) {
      case 'system_init':
        acc.pending ||= result;
        result = '';
        begun.clear(); // the next turn may count its tools from the start again
        nextTurn(acc);
        break;
      case 'assistant': acc.pending += text; break;
      case 'thinking':
        if (!text.trim()) break;
        flush();
        acc.rows.push({ kind: 'thinking', label: 'Thinking', ...row(text.trim()) });
        break;
      case 'tool_start':
      case 'tool_end':
        if (!tool) break;
        // Some agents report only the end of a tool.
        if (!(kind === 'tool_end' && tool.id && begun.has(tool.id))) {
          flush();
          acc.rows.push({ kind: 'tool', label: tool.name || 'tool', summary: toolSummary(tool.input) || undefined, detail: pretty(tool.input) || undefined });
          if (tool.id) begun.add(tool.id);
        }
        if (tool.error) problem('tool_result', tool.error);
        break;
      case 'error': problem('system', text || event.subtype || 'error'); break;
      case 'result': result = text || result; break;
    }
  }

  return {
    push(chunk) {
      const lines = (rest + chunk).split('\n');
      rest = lines.pop()!;
      lines.forEach(read);
    },
    finalize() { read(rest); rest = ''; },
    rows: () => acc.rows,
    answer: () => acc.pending.trim() || result.trim(),
  };
}
