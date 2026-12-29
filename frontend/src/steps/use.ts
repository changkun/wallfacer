// What a tool was given and what it answered, in parts that a person can read. What something is
// follows from its shape and not from the name of the tool, because every agent has other names.
import type { ActivityRow } from './events';

export interface ChangedLine { sign: '+' | '-' | ' '; text: string }
export interface Field { name: string; value: string }

export type Part =
  | { kind: 'command'; text: string }
  | { kind: 'change'; lines: ChangedLine[] }
  | { kind: 'code'; text: string; path: string }
  | { kind: 'list'; items: { text: string; state: 'open' | 'now' | 'done' }[] }
  | { kind: 'fields'; fields: Field[] }
  | { kind: 'words' | 'text' | 'error'; text: string };

type Data = Record<string, unknown>;
const isData = (v: unknown): v is Data => typeof v === 'object' && v !== null && !Array.isArray(v);
const isText = (v: unknown): v is string => typeof v === 'string' && v.trim() !== '';

/** "max_results" and "maxResults" are "Max results". */
function nameOf(key: string): string {
  const words = key.replace(/([a-z\d])([A-Z])/g, '$1 $2').replace(/[_-]+/g, ' ').trim().toLowerCase();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/** All values with the way to each: "Options › Label". */
function fieldsOf(value: unknown, name = ''): Field[] {
  if (value == null || value === '') return [];
  if (Array.isArray(value)) {
    if (!value.some((v) => typeof v === 'object' && v !== null)) return value.length ? [{ name, value: value.join(', ') }] : [];
    return value.flatMap((v, i) => fieldsOf(v, `${name} ${i + 1}`.trim()));
  }
  if (!isData(value)) return [{ name, value: String(value) }];
  return Object.entries(value).flatMap(([key, v]) => fieldsOf(v, [name, nameOf(key)].filter(Boolean).join(' › ')));
}

/** How many lines around a change are shown. */
const AROUND = 2;

/** What becomes of a text, with the lines around it that stay. */
function changeOf(before: string, after: string): ChangedLine[] {
  const old = before ? before.split('\n') : [];
  const now = after ? after.split('\n') : [];
  let top = 0;
  while (top < old.length && top < now.length && old[top] === now[top]) top++;
  let end = 0;
  while (end < old.length - top && end < now.length - top && old.at(-1 - end) === now.at(-1 - end)) end++;
  const same = (lines: string[]) => lines.map((text): ChangedLine => ({ sign: ' ', text }));
  return [
    ...same(old.slice(Math.max(0, top - AROUND), top)),
    ...old.slice(top, old.length - end).map((text): ChangedLine => ({ sign: '-', text })),
    ...now.slice(top, now.length - end).map((text): ChangedLine => ({ sign: '+', text })),
    ...same(old.slice(old.length - end, old.length - end + AROUND)),
  ];
}

/** The first of these that is there, which is then told. */
function take(of: Data, ...names: string[]): unknown {
  const name = names.find((n) => of[n] !== undefined);
  if (!name) return undefined;
  const value = of[name];
  delete of[name];
  return value;
}

const STATE: Record<string, 'now' | 'done'> = { in_progress: 'now', completed: 'done', complete: 'done', done: 'done' };

function changesOf(of: Data): Part[] {
  const edits = take(of, 'edits');
  const all = Array.isArray(edits) ? edits.filter(isData).map((e) => ({ ...e })) : [of];
  return all.flatMap((e): Part[] => {
    const before = take(e, 'old_string', 'oldString', 'oldText');
    const after = take(e, 'new_string', 'newString', 'newText');
    if (typeof before !== 'string' && typeof after !== 'string') return [];
    return [{ kind: 'change', lines: changeOf(typeof before === 'string' ? before : '', typeof after === 'string' ? after : '') }];
  });
}

function givenOf(input: unknown, path: string): Part[] {
  if (isText(input)) {
    // Some agents hand over a change as text.
    if (/^(\*\*\* |--- |diff --git )/.test(input)) return [{ kind: 'change', lines: input.split('\n').map((l) => (/^[+-]/.test(l) ? { sign: l[0] as '+' | '-', text: l.slice(1) } : { sign: ' ', text: l })) }];
    return [{ kind: 'text', text: input }];
  }
  if (!isData(input)) return [];
  // What is taken is taken from a copy: the input belongs to the event.
  const of = { ...input };
  const parts: Part[] = [];
  const command = take(of, 'command', 'cmd');
  if (isText(command)) parts.push({ kind: 'command', text: command });
  else if (Array.isArray(command)) parts.push({ kind: 'command', text: command.join(' ') });
  // The row says these already.
  take(of, 'description');
  if (path) take(of, 'file_path', 'filePath', 'path');
  parts.push(...changesOf(of));
  const content = take(of, 'content', 'file_text');
  if (isText(content)) parts.push(path ? { kind: 'code', text: content, path } : { kind: 'text', text: content });
  const todos = take(of, 'todos');
  if (Array.isArray(todos)) {
    const items = todos.filter(isData).map((t) => ({ text: String(t.content ?? t.title ?? t.text ?? ''), state: STATE[String(t.status)] ?? 'open' as const }));
    if (items.length) parts.push({ kind: 'list', items });
  }
  const fields = fieldsOf(of);
  if (fields.length) parts.push({ kind: 'fields', fields });
  return parts;
}

function answerOf(output: string): Part {
  if (/^\s*[[{]/.test(output)) {
    try {
      const fields = fieldsOf(JSON.parse(output));
      if (fields.length && fields.every((f) => f.name)) return { kind: 'fields', fields };
    } catch { /* It only looks like data, or its middle is left out. */ }
  }
  return { kind: 'text', text: output };
}

/** What there is to see of a step beside its line, from what it was given to what came of it. */
export function partsOf(row: ActivityRow): Part[] {
  const parts = row.kind === 'tool' ? givenOf(row.input, row.path ?? '') : [];
  // One short value is in the line of the step.
  const said = parts.length === 1 && parts[0].kind !== 'command' && !row.output && !row.error && textOf(parts[0]) === row.summary;
  // That a file was written is said by what was written.
  const written = parts.some((p) => p.kind === 'change' || p.kind === 'code');
  return [
    ...(said ? [] : parts),
    ...(row.detail ? [{ kind: 'words', text: row.detail } as const] : []),
    ...(row.output && !written ? [answerOf(row.output)] : []),
    ...(row.error ? [{ kind: 'error', text: row.error } as const] : []),
  ];
}

function textOf(part: Part): string {
  switch (part.kind) {
    case 'change': return part.lines.map((l) => l.text).join('\n');
    case 'list': return part.items.map((i) => i.text).join('\n');
    case 'fields': return part.fields.map((f) => f.value).join('\n');
    default: return part.text;
  }
}

/** Every word of a step, for whoever looks for one. */
export const wordsOf = (row: ActivityRow) => [row.label, row.summary, row.preview, row.path, ...partsOf(row).map(textOf)].filter(Boolean).join('\n').toLowerCase();
