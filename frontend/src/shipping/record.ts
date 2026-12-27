// What the record of a repository says in words.
import type { Full } from '../api/types';
import type { RecordChange, RecordEntry, RecordOnly } from '../api/types.gen';
import { people, type Fact } from './facts';

export type Change = Full<RecordChange>;
export type Entry = Full<RecordEntry>;

const AUTOMATION = 'automation';

export const ONLY: { value: RecordOnly | ''; label: string }[] = [
  { value: '', label: 'All changes' },
  { value: 'automation', label: 'Accepted without a person' },
  { value: 'untested', label: 'Not tested' },
  { value: 'except', label: 'With an exception' },
  { value: 'unsaid', label: 'Without a record' },
];

export const NONE_FOUND: Record<RecordOnly | '', string> = {
  '': 'Nothing is on the branch yet.',
  automation: 'A person has accepted every change that has a record.',
  untested: 'Every change that has a record was tested.',
  except: 'No rule was left aside.',
  unsaid: 'Every change has a record.',
};

/** Who accepted the work, or '' when it is not said. */
export const acceptedBy = (entry: Entry) => (entry.by === AUTOMATION ? 'no person' : entry.by);

/** The one line about a change: who accepted it, and what had looked at it. */
export function changeFact(change: Change): Fact {
  const { entries } = change;
  const by = [...new Set(entries.map(acceptedBy).filter(Boolean))];
  if (!entries.length || !by.length) return { dot: 'none', text: `Not said · committed by ${change.author}` };
  const every = (has: (e: Entry) => string) => entries.every((e) => has(e));
  const parts = [
    `Accepted by ${people(by)}`, every((e) => e.tested) && 'tested', every((e) => e.reviewed) && 'reviewed',
    entries.some((e) => e.except.length) && 'with an exception',
  ].filter(Boolean);
  return { dot: entries.some((e) => e.except.length) ? 'warn' : 'ok', text: parts.join(' · ') };
}

/** What an entry says, each with its name. */
export function entryLines(entry: Entry): { name: string; text: string }[] {
  return [
    { name: 'Accepted', text: entry.by === AUTOMATION ? 'by the automation, without a person' : entry.by && `by ${entry.by}` },
    { name: 'Tested', text: entry.tested.replaceAll('`', '') },
    { name: 'Reviewed', text: entry.reviewed },
    { name: 'Looked at', text: entry.looked_at },
    ...entry.except.map((text) => ({ name: 'Exception', text })),
  ].filter((l) => l.text);
}
