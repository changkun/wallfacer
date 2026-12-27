// What the pages of the notes say about the values of the server.
import type { Way } from '../shipping/way';
import type { Note, Proposal } from './server';

export const titleOf = (note: Pick<Note, 'title'>) => note.title || 'Without a title';

/** A proposal that nobody has decided about, or whose task is gone. */
export const isOpen = (p: Proposal, taskIsGone: (id: string) => boolean) => !p.dismissed && !p.spec && (!p.task || taskIsGone(p.task));

/** How far the work of a task has come on its way to its users: "On main", "Released in v0.8.0". */
export function farOf(ways: Way[]): string {
  return [...new Set(ways.map(({ stages, branch, pull }) => {
    const done = (name: string) => stages.find((s) => s.name === name && s.state === 'done');
    const released = done('released');
    if (released) return released.of ? `Released in ${released.of}` : 'Released';
    if (done('branch')) return `On ${branch}`;
    return pull ? `Pull request #${pull.number}` : '';
  }).filter(Boolean))].join(', ');
}
