// What the pages of the notes say about the values of the server.
import type { NoteProblem } from '../api/types.gen';
import type { Way } from '../shipping/way';
import type { Note, Proposal } from './server';

export const PROBLEM: Record<NoteProblem, string> = {
  interrupted: 'Wallfacer was stopped while the note was written up.',
  limit: 'The agent is at its usage limit, so the note was not written up. Try again later.',
  no_agent: 'The program of the agent is not on this computer, so the note was not written up. Choose another one under Settings, Harness.',
  no_answer: 'The agent gave no answer, so the note was not written up.',
  no_form: 'The answer of the agent did not have the right form, twice. The note is as it was.',
  too_long: 'The agent took too long, so the note was not written up.',
  not_saved: 'The write-up could not be saved. Check that there is room on the disk.',
};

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
