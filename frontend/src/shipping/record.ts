// What the record of a repository says in words.
import type { RecordChange, RecordEntry, RecordOnly } from '../api/types.gen';
import type { IconName } from '../ui/icons';
import { people } from './facts';

export type Change = RecordChange;
export type Entry = RecordEntry;

const AUTOMATION = 'automation';
const NOBODY = 'no person';

export const ONLY: { value: RecordOnly | ''; label: string }[] = [
  { value: '', label: 'All changes' },
  { value: 'automation', label: 'Accepted without a person' },
  { value: 'untested', label: 'Not tested' },
  { value: 'except', label: 'With an exception' },
  { value: 'unsaid', label: 'Not recorded' },
];

export const NONE_FOUND: Record<RecordOnly | '', string> = {
  '': 'Nothing is on the branch yet.',
  automation: 'A person accepted every recorded change.',
  untested: 'Every recorded change was tested.',
  except: 'There were no exceptions.',
  unsaid: 'Every change has a record.',
};

/** Who accepted the work, or '' when it is not said. */
const acceptedBy = (entry: Entry) => (entry.by === AUTOMATION ? NOBODY : entry.by);

/** Who stands behind a change: whoever accepted it, or its author where that is not recorded. */
export function whoOf({ entries, author }: Change): { person: string; text: string } {
  const by = [...new Set(entries.map(acceptedBy).filter(Boolean))];
  if (!by.length) return { person: author, text: '' };
  return { person: by[0] === NOBODY ? author : by[0]!, text: `Accepted by ${people(by)}` };
}

export interface Sign { icon: IconName; name: string; hue: string }

/** What had looked at a change before it came onto the branch. */
export function signsOf({ entries }: Change): Sign[] {
  const every = (has: (e: Entry) => string) => entries.length > 0 && entries.every((e) => has(e));
  return [
    ...(every((e) => e.tested) ? [{ icon: 'test', name: 'Tested', hue: 'var(--ok)' } as const] : []),
    ...(every((e) => e.reviewed) ? [{ icon: 'review', name: 'Reviewed', hue: 'var(--ok)' } as const] : []),
    ...(entries.some((e) => e.except.length) ? [{ icon: 'warning', name: 'With an exception', hue: 'var(--warn)' } as const] : []),
  ];
}

/** What an entry says, each with its name. */
export function entryLines(entry: Entry): { name: string; text: string }[] {
  return [
    { name: 'Accepted', text: entry.by === AUTOMATION ? 'automatically, without a person' : entry.by && `by ${entry.by}` },
    { name: 'Tested', text: entry.tested.replaceAll('`', '') },
    { name: 'Reviewed', text: entry.reviewed },
    { name: 'Reviewed by a person', text: entry.looked_at },
    ...entry.except.map((text) => ({ name: 'Exception', text })),
  ].filter((l) => l.text);
}
