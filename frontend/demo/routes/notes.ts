// The notes, and the tasks that are made of what a note proposes.
import type { Note } from '../../src/api/types.gen';
import { answerTo } from '../answers';
import { notFound } from '../refusal';
import type { World } from '../world';
import { newTask } from './tasks';
import type { Table } from './table';

const read = async (world: World, id: string) => (world.saidAt(`/notes/${id}`) as Note | undefined) ?? answerTo('GET /notes/{note}', `/notes/${id}`);
const isOpen = (proposal: Note['proposals'][number]) => !proposal.task && !proposal.spec && !proposal.dismissed;

/** How many proposals of a note wait for the person. */
export const openIn = async (world: World, id: string) => (await read(world, id)).proposals.filter(isOpen).length;

async function change(world: World, id: string, proposal: string, to: Partial<Note['proposals'][number]>): Promise<Note> {
  const note = await read(world, id);
  if (!note.proposals.some((p) => p.id === proposal)) throw notFound();
  const next = { ...note, proposals: note.proposals.map((p) => (p.id === proposal ? { ...p, ...to } : p)) };
  world.sayAt(`/notes/${id}`, next);
  return next;
}

export const notes: Table = {
  'GET /notes': async ({ world }, { query }) => {
    const words = (query.get('q') ?? '').toLowerCase();
    const { notes: all } = await answerTo('GET /notes', '/notes');
    const now = await Promise.all(all.map(async (entry) => ({ ...entry, open: await openIn(world, entry.id) })));
    return { notes: now.filter(({ name, about }) => `${name}\n${about}`.toLowerCase().includes(words)) };
  },
  'GET /notes/{note}': ({ world }, { at: { note } }) => read(world, note),
  'POST /notes/{note}/proposals/{proposal}/task': async ({ world, board }, { at: { note, proposal } }) => {
    const { title, prompt } = (await read(world, note)).proposals.find((p) => p.id === proposal) ?? {};
    if (!title || !prompt) throw notFound();
    const task = newTask({ title, prompt });
    world.add(task);
    board.automate();
    return change(world, note, proposal, { task: task.id });
  },
  'PUT /notes/{note}/proposals/{proposal}': ({ world }, { at: { note, proposal }, body: { dismissed } }) => change(world, note, proposal, { dismissed }),
};
