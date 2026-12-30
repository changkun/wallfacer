// What is known about a change on the branch, in words.
import type { RecordEntry, RecordOnly, ShippingChange } from '../api/types.gen';
import { t } from '../i18n';
import { people } from './facts';

export type Entry = RecordEntry;

const AUTOMATION = 'automation';
const nameOf = (by: string) => (by === AUTOMATION ? t('automation') : by);

export const ONLY: { value: RecordOnly | ''; label: string }[] = [
  { value: '', label: t('All') },
  { value: 'automation', label: t('Automatic', { as: 'approval' }) },
  { value: 'untested', label: t('Untested') },
  { value: 'except', label: t('Exceptions') },
  { value: 'unsaid', label: t('Unrecorded') },
];

/** Who stands behind a change: whoever approved it, or its author where that is not recorded. */
export function whoOf({ entries, author }: ShippingChange): { person: string; text: string } {
  const by = [...new Set(entries.map((e) => e.by).filter(Boolean))];
  if (!by.length) return { person: author, text: author };
  return { person: by[0] === AUTOMATION ? author : by[0]!, text: t('Approved by {0}', people(by.map(nameOf))) };
}

const GAPS: [name: string, has: (c: ShippingChange) => boolean][] = [
  [t('Not tested'), ({ entries }) => entries.some((e) => !e.tested)],
  [t('Not approved'), ({ entries }) => entries.some((e) => e.by === AUTOMATION)],
  [t('Exception'), ({ entries }) => entries.some((e) => e.except.length)],
  [t('Breaking'), (c) => c.breaking],
];

/** What a change lacks, and whether that sets it apart: what is so for all of them calls nobody. */
export function gapsOf(changes: ShippingChange[]): (change: ShippingChange) => { text: string; apart: boolean } {
  const recorded = changes.filter((c) => c.entries.length);
  const usual = new Set(GAPS.filter(([, has]) => recorded.length > 1 && recorded.every(has)).map(([name]) => name));
  return (change) => {
    const gaps = GAPS.filter(([, has]) => has(change)).map(([name]) => name);
    return { text: gaps.join(t(', ')), apart: gaps.some((name) => !usual.has(name)) };
  };
}

/** What an entry says, each with its name. */
export function entryLines(entry: Entry): { name: string; text: string }[] {
  return [
    { name: t('Approved', { as: 'by a person' }), text: entry.by && t('by {0}', nameOf(entry.by)) },
    { name: t('Tested'), text: entry.tested.replaceAll('`', '') },
    { name: t('Reviewed'), text: entry.reviewed },
    { name: t('Files reviewed'), text: entry.looked_at },
    ...entry.except.map((text) => ({ name: t('Exception'), text })),
  ].filter((l) => l.text);
}
