// What is known about a change on the branch, in words.
import type { RecordEntry, RecordOnly, ShippingChange } from '../api/types.gen';
import { people } from './facts';
import { kindName } from './kinds';

export type Entry = RecordEntry;

const AUTOMATION = 'automation';

export const ONLY: { value: RecordOnly | ''; label: string }[] = [
  { value: '', label: 'All' },
  { value: 'automation', label: 'Automatic' },
  { value: 'untested', label: 'Untested' },
  { value: 'except', label: 'Exceptions' },
  { value: 'unsaid', label: 'Unrecorded' },
];

/** "fix(cli): count the empty lines" is a sentence of its own where the kind is no matter. */
export function titleOf({ title, task }: ShippingChange): string {
  const [, kind, rest] = task ? [] : /^(\w+)(?:\([^)]*\))?!?: +(.+)$/.exec(title) ?? [];
  return kind && rest && kindName(kind) !== kind ? rest[0]!.toUpperCase() + rest.slice(1) : title;
}

/** Who stands behind a change: whoever approved it, or its author where that is not recorded. */
export function whoOf({ entries, author }: ShippingChange): { person: string; text: string } {
  const by = [...new Set(entries.map((e) => e.by).filter(Boolean))];
  if (!by.length) return { person: author, text: author };
  return { person: by[0] === AUTOMATION ? author : by[0]!, text: `Approved by ${people(by)}` };
}

const GAPS: [name: string, has: (c: ShippingChange) => boolean][] = [
  ['Not tested', ({ entries }) => entries.some((e) => !e.tested)],
  ['Not approved', ({ entries }) => entries.some((e) => e.by === AUTOMATION)],
  ['Exception', ({ entries }) => entries.some((e) => e.except.length)],
  ['Breaking', (c) => c.breaking],
];

/** What a change lacks, and whether that sets it apart: what is so for all of them calls nobody. */
export function gapsOf(changes: ShippingChange[]): (change: ShippingChange) => { text: string; apart: boolean } {
  const recorded = changes.filter((c) => c.entries.length);
  const usual = new Set(GAPS.filter(([, has]) => recorded.length > 1 && recorded.every(has)).map(([name]) => name));
  return (change) => {
    const gaps = GAPS.filter(([, has]) => has(change)).map(([name]) => name);
    return { text: gaps.join(', '), apart: gaps.some((name) => !usual.has(name)) };
  };
}

/** What an entry says, each with its name. */
export function entryLines(entry: Entry): { name: string; text: string }[] {
  return [
    { name: 'Approved', text: entry.by && `by ${entry.by}` },
    { name: 'Tested', text: entry.tested.replaceAll('`', '') },
    { name: 'Reviewed', text: entry.reviewed },
    { name: 'Files reviewed', text: entry.looked_at },
    ...entry.except.map((text) => ({ name: 'Exception', text })),
  ].filter((l) => l.text);
}
