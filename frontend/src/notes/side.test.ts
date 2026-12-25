// Beside an open note: where it comes from, what there is to do, and what became of it.
import { beforeEach, describe, expect, it } from 'vitest';
import { aSpec, specTree } from '../../tests/chat';
import { aNote, aProposal, NotesWithQuestions } from '../../tests/notes';
import { control, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';
import { aTask } from '../../tests/task';
import { useChatStore } from '../chat/chats';
import { useChatWindowStore } from '../chat/chatWindow';
import { NEW } from '../chat/talks';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useToastStore } from '../ui/toast';
import type { Note } from './server';

const HERE = '/notes/2026-12-21-planning';
const P1 = `${HERE}/proposals/p1`;
let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const part = (name: string) => document.querySelector<HTMLElement>(`aside section[aria-label="${name}"]`);
const says = (name: string) => (part(name) ? wordsOf(part(name)!) : null);

/** A server whose answers change the note that it has. */
async function open(over: Partial<Note>, changes: Record<string, (body: never) => Partial<Note>> = {}, answers: Record<string, unknown> = {}) {
  let now = aNote({ transcript: true, write_up: { state: 'done' }, ...over });
  const server = serve({
    [`GET ${HERE}`]: () => now,
    ...Object.fromEntries(Object.entries(changes).map(([call, change]) => [call, (body: never) => (now = { ...now, ...change(body) })])),
    ...answers,
  });
  useTaskStore().replace([]);
  await show(NotesWithQuestions, { pinia, at: HERE });
  await settle();
  return server;
}

it('says which event the note comes from, and who was there', async () => {
  await open({
    people: ['Anna', 'Bob'],
    event: { calendar: 'c', uid: 'u', title: 'Weekly <b>sync</b>', start: new Date(2026, 11, 21, 10).toISOString(), end: new Date(2026, 11, 21, 11).toISOString(), place: 'Room 2' },
  } as Partial<Note>);
  expect(says('Comes from')).toMatch(/Weekly <b>sync<\/b>.*Dec 21.* to .* · Room 2$/);
  expect(says('People')).toContain('Anna, Bob');
  expect(part('To do')).toBeNull();
  expect(part('Became')).toBeNull();
});

describe('a proposal', () => {
  it('shows for whom it is, what the agent would be told, and the sentence it comes from', async () => {
    await open({ proposals: [aProposal({ for: 'Bob', prompt: `Add a search to the **list**. ${'It looks at the titles. '.repeat(10)}` })] });
    expect(says('To do')).toContain('For Bob');
    expect(says('To do')).toContain('Add a search to the list.');
    expect(says('To do')).toContain('“We need a search.”');
    expect(says('To do')).not.toContain('Not found');
    await press('Show all');
    expect(part('To do')!.querySelector('strong')!.textContent).toBe('list');
  });

  it('says when its sentence was not found, and that something like it is there', async () => {
    await open({ proposals: [aProposal({ found: false, same: { kind: 'task', id: 't7' } })] }, {}, { 'GET /tasks/t7': aTask({ id: 't7', title: 'Search in the list' }) });
    expect(says('To do')).toContain('Not found in the note or its transcript');
    expect(says('To do')).toContain('There is a task for this already');
    expect(control('Search in the list').getAttribute('href')).toContain('t7');
  });

  it('becomes a task, and says how that is getting on', async () => {
    const server = await open({ proposals: [aProposal()] }, { [`POST ${P1}/task`]: () => ({ proposals: [aProposal({ task: 't1' })] }) }, {
      'GET /tasks/t1': aTask({ id: 't1', title: 'Add a search', status: 'in_progress' }),
    });
    await press('Make a task');
    expect(server.sent(`POST ${P1}/task`)).toHaveLength(1);
    expect(part('To do')).toBeNull();
    expect(says('Became')).toMatch(/Add a search ?In progress$/);
  });

  it('stays when the task was not made', async () => {
    await open({ proposals: [aProposal()] }, {}, { [`POST ${P1}/task`]: new Refusal(500, 'The task could not be saved.', 'task_not_saved') });
    await press('Make a task');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual([expect.stringContaining('The task was not made.')]);
    expect(says('To do')).toContain('Add a search');
  });

  it('is to do again when its task is gone', async () => {
    await open({ proposals: [aProposal({ task: 't1' })] }, {}, { 'GET /tasks/t1': new Refusal(404, 'There is no such task.') });
    expect(says('To do')).toContain('Its task was deleted, or you cannot see it.');
    expect(part('Became')).toBeNull();
  });

  it('can be dismissed and taken back', async () => {
    const server = await open({ proposals: [aProposal()] }, { [`PUT ${P1}`]: ({ dismissed }: { dismissed: boolean }) => ({ proposals: [aProposal({ dismissed })] }) });
    await press('Dismiss');
    expect(says('To do')).toContain('Nothing is left.');
    await press('1 dismissed');
    await press('Take back “Add a search”');
    expect(server.sent(`PUT ${P1}`)).toEqual([{ dismissed: true }, { dismissed: false }]);
    expect(control('Make a task')).toBeTruthy();
  });

  it('says that an agent may start at once when the workspace gives tasks to agents by itself', async () => {
    await open({ proposals: [aProposal()] });
    expect(says('To do')).not.toContain('may start');
    const workspace = useOpenWorkspaceStore();
    workspace.state = { ...workspace.state, automation: { ...workspace.state?.automation, autoimplement: true } } as never;
    await settle();
    expect(says('To do')).toContain('an agent may start on a task as soon as you make it');
  });
});

describe('the chat', () => {
  const draft = () => useChatStore().kept(NEW).text;

  it('gets a proposal as a draft that is not sent, after what was typed there', async () => {
    const server = await open({ proposals: [aProposal()] });
    useChatStore().keep(NEW, { text: 'Typed before' });
    await press('Discuss');
    expect(draft()).toBe('Typed before\n\nAbout “Add a search” from the note “Planning” (2026-12-21-planning):\n\nAdd a search to the **list**.');
    expect(useChatWindowStore().open).toBe(true);
    expect(server.calls.filter((c) => !c.call.startsWith('GET'))).toEqual([]);
  });

  it('is asked for a spec, which does not name the note', async () => {
    await open({ proposals: [aProposal({ kind: 'spec' })] });
    await press('Write a spec');
    expect(draft()).toBe('Write a spec with the title “Add a search”.\n\nAdd a search to the **list**.');
  });

  it('is asked for a spec also when the agent proposed a task', async () => {
    await open({ proposals: [aProposal()] });
    await press('More for “Add a search”');
    await press('Write a spec instead');
    expect(draft()).toContain('Write a spec with the title “Add a search”.');
  });
});

describe('what became of it', () => {
  const way = (over: object) => ({ repository: 'tally', folder: '/code/tally', branch: 'main', pull: null, stages: [], ...over });

  it('says where the work of a task is', async () => {
    await open({ proposals: [aProposal({ task: 't1' }), aProposal({ id: 'p2', task: 't2' })] }, {}, {
      'GET /tasks/t1': aTask({ id: 't1', title: 'Add a search', status: 'done', branch_name: 'task/t1' } as never),
      'GET /tasks/t2': aTask({ id: 't2', title: 'New logo', status: 'done', branch_name: 'task/t2' } as never),
      'GET /tasks/t1/shipping': { ways: [way({ stages: [{ name: 'branch', state: 'done' }, { name: 'released', state: 'done', of: 'v0.8.0' }] })] },
      'GET /tasks/t2/shipping': { ways: [way({ stages: [{ name: 'branch', state: 'done' }, { name: 'released', state: 'waiting' }] })] },
    });
    expect(says('Became')).toContain('Released in v0.8.0');
    expect(says('Became')).toContain('On main');
  });

  it('names the spec that was written, with its state', async () => {
    await open({ proposals: [aProposal({ kind: 'spec', spec: { kind: 'spec', id: 'local/search.md', folder: '/w/app', title: 'Add a search' } })] }, {}, {
      'GET /specs/tree': specTree(aSpec('local/search.md', 'Add a search')),
    });
    expect(says('Became')).toContain('Add a search');
    expect(part('To do')).toBeNull();
  });
});
