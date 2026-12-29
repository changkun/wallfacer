// Beside an open note: where it comes from, what there is to do, and what became of it.
import { beforeEach, describe, expect, it } from 'vitest';
import { specTree } from '../../tests/chat';
import { aNote, aProposal, NotesWithQuestions } from '../../tests/notes';
import { control, press, Refusal, serve, settle, show, stores, wordsOf, type Answers } from '../../tests/page';
import { aSpec } from '../../tests/specs';
import { aTask } from '../../tests/task';
import { useChatWindowStore } from '../chat/chatWindow';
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

/** Shows a note. An answer of the server can change it. */
async function open<Call extends string>(over: Partial<Note>, answers?: Answers<Call>) {
  let now = aNote({ transcript: true, write_up: { state: 'done' }, ...over });
  const server = serve({ [`GET ${HERE}`]: () => now }, answers);
  useTaskStore().replace([]);
  await show(NotesWithQuestions, { pinia, at: HERE });
  await settle();
  return { ...server, change: (to: Partial<Note>) => (now = { ...now, ...to }) };
}

it('has the event only by its time and place while the note has its name', async () => {
  await open({ name: 'Planning', event: { calendar: 'c', uid: 'u', title: 'Planning', start: new Date(2026, 11, 21, 10).toISOString(), end: new Date(2026, 11, 21, 11).toISOString(), place: 'Room 2' } });
  expect(says('Event')).not.toContain('Planning');
  expect(says('Event')).toMatch(/ · Room 2$/);
});

it('says which event the note comes from, and who was there', async () => {
  await open({
    people: ['Anna', 'Bob'],
    event: { calendar: 'c', uid: 'u', title: 'Weekly <b>sync</b>', start: new Date(2026, 11, 21, 10).toISOString(), end: new Date(2026, 11, 21, 11).toISOString(), place: 'Room 2' },
  });
  expect(says('Event')).toMatch(/Weekly <b>sync<\/b>.*Dec 21.* to .* · Room 2$/);
  expect(says('People')).toContain('Anna, Bob');
  expect(part('Proposals')).toBeNull();
  expect(part('Created')).toBeNull();
});

/** Opens the one with this title. */
const unfold = (title = 'Add a search') => press(new RegExp(`^${title}`), part('Proposals')!);

describe('a proposal', () => {
  it('is its title and for whom it is, and opens to what the agent would be told and the sentence it comes from', async () => {
    await open({ proposals: [aProposal({ for: 'Bob' }), aProposal({ id: 'p2', title: 'New logo' })] });
    expect(says('Proposals')).toBe('ProposalsAdd a search For BobNew logo');
    await unfold();
    expect(says('Proposals')).toContain('Add a search to the list.');
    expect(part('Proposals')!.querySelector('strong')!.textContent).toBe('list');
    expect(says('Proposals')).toContain('“We need a search.”');
    expect(says('Proposals')).not.toContain('not found');
    await unfold();
    expect(says('Proposals')).toBe('ProposalsAdd a search For BobNew logo');
  });

  it('says when its sentence was not found, and that something like it is there', async () => {
    await open({ proposals: [aProposal({ found: false, same: { kind: 'task', id: 't7' } })] }, { 'GET /tasks/t7': aTask({ id: 't7', title: 'Search in the list' }) });
    await unfold();
    expect(says('Proposals')).toContain('Quote not found in the note');
    expect(says('Proposals')).toContain('A similar task exists');
    expect(control('Search in the list').getAttribute('href')).toContain('t7');
  });

  it('becomes a task, and says how that is getting on', async () => {
    const server = await open({ proposals: [aProposal()] }, {
      'GET /tasks/t1': aTask({ id: 't1', title: 'Add a search', status: 'in_progress' }),
    });
    server.answers({ [`POST ${P1}/task`]: () => server.change({ proposals: [aProposal({ task: 't1' })] }) });
    await unfold();
    await press('Create task');
    expect(server.sent(`POST ${P1}/task`)).toHaveLength(1);
    expect(part('Proposals')).toBeNull();
    expect(says('Created')).toMatch(/Add a search ?In progress$/);
  });

  it('stays when the task was not made', async () => {
    await open({ proposals: [aProposal()] }, { [`POST ${P1}/task`]: new Refusal(500, 'The task could not be saved.', 'task_not_saved') });
    await unfold();
    await press('Create task');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual([expect.stringContaining('The task was not created.')]);
    expect(says('Proposals')).toContain('Add a search');
  });

  it('is to do again when its task is gone', async () => {
    await open({ proposals: [aProposal({ task: 't1' })] }, { 'GET /tasks/t1': new Refusal(404, 'There is no such task.') });
    await unfold();
    expect(says('Proposals')).toContain('Its task was deleted or is not visible to you.');
    expect(part('Created')).toBeNull();
  });

  it('can be dismissed and taken back', async () => {
    const server = await open({ proposals: [aProposal()] });
    server.answers({ [`PUT ${P1}`]: ({ dismissed }: { dismissed: boolean }) => server.change({ proposals: [aProposal({ dismissed })] }) });
    await unfold();
    await press('Dismiss');
    expect(says('Proposals')).toBe('Proposals1 dismissed');
    await press('1 dismissed');
    await press('Restore “Add a search”');
    expect(server.sent(`PUT ${P1}`)).toEqual([{ dismissed: true }, { dismissed: false }]);
    expect(control(/^Add a search/, part('Proposals')!)).toBeTruthy();
  });

  it('says that an agent may start at once when the workspace gives tasks to agents by itself', async () => {
    await open({ proposals: [aProposal()] });
    await unfold();
    expect(says('Proposals')).not.toContain('may start');
    const workspace = useOpenWorkspaceStore();
    workspace.state = { ...workspace.state, automation: { ...workspace.state?.automation, autoimplement: true } } as never;
    await settle();
    expect(says('Proposals')).toContain('The task may start automatically');
  });
});

describe('the chat', () => {
  /** What the window puts into the field of a new chat, after what is there. */
  const draft = () => useChatWindowStore().begun?.text;

  it('gets a proposal as the beginning of a message, which is not sent', async () => {
    const server = await open({ proposals: [aProposal()] });
    await unfold();
    await press('Discuss');
    expect(draft()).toBe('About “Add a search” from the note “Planning” (2026-12-21-planning):\n\nAdd a search to the **list**.');
    expect(useChatWindowStore().open).toBe(true);
    expect(server.calls.filter((c) => !c.call.startsWith('GET'))).toEqual([]);
  });

  it('is asked for a spec, which does not name the note', async () => {
    await open({ proposals: [aProposal({ kind: 'spec' })] });
    await unfold();
    await press('Create spec');
    expect(draft()).toBe('Write a spec with the title “Add a search”.\n\nAdd a search to the **list**.');
  });

  it('is asked for a spec also when the agent proposed a task', async () => {
    await open({ proposals: [aProposal()] });
    await unfold();
    await press('More for “Add a search”');
    await press('Create spec instead');
    expect(draft()).toContain('Write a spec with the title “Add a search”.');
  });
});

describe('what became of it', () => {
  const way = (over: object) => ({ repository: 'tally', folder: '/code/tally', branch: 'main', pull: null, stages: [], ...over });

  it('says where the work of a task is', async () => {
    await open({ proposals: [aProposal({ task: 't1' }), aProposal({ id: 'p2', task: 't2' })] }, {
      'GET /tasks/t1': aTask({ id: 't1', title: 'Add a search', status: 'done', branch_name: 'task/t1' }),
      'GET /tasks/t2': aTask({ id: 't2', title: 'New logo', status: 'done', branch_name: 'task/t2' }),
      'GET /tasks/t1/shipping': { ways: [way({ stages: [{ name: 'branch', state: 'done' }, { name: 'released', state: 'done', of: 'v0.8.0' }] })] },
      'GET /tasks/t2/shipping': { ways: [way({ stages: [{ name: 'branch', state: 'done' }, { name: 'released', state: 'waiting' }] })] },
    });
    expect(says('Created')).toContain('Released in v0.8.0');
    expect(says('Created')).toContain('On main');
  });

  it('names the spec that was written, with its state', async () => {
    await open({ proposals: [aProposal({ kind: 'spec', spec: { kind: 'spec', id: 'local/search.md', folder: '/w/app', title: 'Add a search' } })] }, {
      'GET /specs/tree': specTree(aSpec('local/search.md', { title: 'Add a search' })),
    });
    expect(says('Created')).toContain('Add a search');
    expect(part('Proposals')).toBeNull();
  });
});
