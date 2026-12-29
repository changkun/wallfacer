// In an open note: where it comes from, what there is to do, and what became of it.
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

const facts = () => wordsOf(document.querySelector<HTMLElement>('.note-facts')!);
/** The entries of what there is to do, by their title. */
const item = (title = 'Add a search') => document.querySelector<HTMLElement>(`[role="textbox"] [role="group"][aria-label="${title}"]`);
const says = (title?: string) => (item(title) ? wordsOf(item(title)!) : null);
/** What is in the text from top to bottom. */
const lines = () => [...document.querySelector('[role="textbox"]')!.children].map((l) => wordsOf(l as HTMLElement).replaceAll('\u200b', '')).filter(Boolean);
const WRITTEN = '## Summary\n\nWe ship.\n\n## To do\n\n- Bob: Add a search\n- New logo';

/** Shows a note. An answer of the server can change it. */
async function open<Call extends string>(over: Partial<Note>, answers?: Answers<Call>) {
  let now = aNote({ transcript: true, write_up: { state: 'done' }, ...over });
  const server = serve({ [`GET ${HERE}`]: () => now }, answers);
  useTaskStore().replace([]);
  await show(NotesWithQuestions, { pinia, at: HERE });
  await settle();
  return { ...server, change: (to: Partial<Note>) => (now = { ...now, ...to }) };
}

const EVENT = { calendar: 'c', uid: 'u', title: 'Planning', start: new Date(2026, 11, 21, 10).toISOString(), end: new Date(2026, 11, 21, 11).toISOString(), place: 'Room 2' };
it('has the time and the place of its event, whose name it has', async () => {
  await open({ name: 'Planning', event: EVENT });
  expect(facts()).not.toContain('Planning');
  expect(facts()).toMatch(/Dec 21.* to .* · Room 2$/);
  // The time of the note itself, which is the same, is not there besides.
  expect(facts().split('Dec 21')).toHaveLength(2);
});

it('says which event the note comes from, and who was there', async () => {
  await open({ people: ['Anna', 'Bob'], event: { ...EVENT, title: 'Weekly <b>sync</b>' } });
  expect(facts()).toMatch(/^Weekly <b>sync<\/b> · .* · Room 2 ?Anna ?Bob$/);
});

it('stands once, in the text: each entry names at its end what it can become', async () => {
  await open({ text: WRITTEN, proposals: [aProposal({ for: 'Bob' }), aProposal({ id: 'p2', title: 'New logo', kind: 'spec' })] });
  expect(lines()).toEqual(['Summary', 'We ship.', 'To do', '•Add a search For Bob Task', '•New logo Spec']);
  expect(document.body.textContent!.split('New logo')).toHaveLength(2);
  expect(control('Create task', item()!)).toBeTruthy();
  expect(control('Create spec', item('New logo')!)).toBeTruthy();
});

/** Opens the one with this title. */
const unfold = (title = 'Add a search') => press(new RegExp(`^${title}`), item(title)!);

describe('a proposal', () => {
  it('opens to what the agent would be told and the sentence it comes from', async () => {
    await open({ proposals: [aProposal({ for: 'Bob' })] });
    await unfold();
    expect(says()).toContain('Add a search to the list.');
    expect(item()!.querySelector('strong')!.textContent).toBe('list');
    expect(says()).toContain('“We need a search.”');
    // The other thing that it can become has its own name.
    expect(says()).toMatch(/Task.*Discuss ?Spec ?Dismiss$/);
    expect(says()).not.toContain('not found');
    await unfold();
    expect(says()).toBe('•Add a search For Bob Task');
  });

  it('says when its sentence was not found, and that something like it is there', async () => {
    await open({ proposals: [aProposal({ found: false, same: { kind: 'task', id: 't7' } })] }, { 'GET /tasks/t7': aTask({ id: 't7', title: 'Search in the list' }) });
    await unfold();
    expect(says()).toContain('Quote not found in the note');
    expect(says()).toContain('A similar task exists');
    expect(control('Search in the list').getAttribute('href')).toContain('t7');
  });

  it('becomes a task with one press, and says how that is getting on in the same place', async () => {
    const server = await open({ text: WRITTEN, proposals: [aProposal({ for: 'Bob' }), aProposal({ id: 'p2', title: 'New logo' })] }, {
      'GET /tasks/t1': aTask({ id: 't1', title: 'Add a search', status: 'in_progress' }),
    });
    server.answers({ [`POST ${P1}/task`]: () => server.change({ proposals: [aProposal({ for: 'Bob', task: 't1' }), aProposal({ id: 'p2', title: 'New logo' })] }) });
    await press('Create task', item()!);
    expect(server.sent(`POST ${P1}/task`)).toHaveLength(1);
    expect(lines().slice(-2)).toEqual(['Add a searchRunning', '•New logo Task']);
    expect(control('Add a search', item()!).getAttribute('href')).toContain('t1');
  });

  it('stays when the task was not made', async () => {
    await open({ proposals: [aProposal()] }, { [`POST ${P1}/task`]: new Refusal(500, 'The task could not be saved.', 'task_not_saved') });
    await press('Create task');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual([expect.stringContaining('The task was not created.')]);
    expect(says()).toContain('Add a search');
  });

  it('is to do again when its task is gone', async () => {
    await open({ proposals: [aProposal({ task: 't1' })] }, { 'GET /tasks/t1': new Refusal(404, 'There is no such task.') });
    await unfold();
    expect(says()).toContain('Its task was deleted or is not visible to you.');
    expect(control('Create task', item()!)).toBeTruthy();
  });

  it('can be dismissed and taken back', async () => {
    const server = await open({ proposals: [aProposal()] });
    server.answers({ [`PUT ${P1}`]: ({ dismissed }: { dismissed: boolean }) => server.change({ proposals: [aProposal({ dismissed })] }) });
    await unfold();
    await press('Dismiss');
    expect(says()).toBe('•Add a searchRestore');
    await press('Restore');
    expect(server.sent(`PUT ${P1}`)).toEqual([{ dismissed: true }, { dismissed: false }]);
    expect(control('Create task', item()!)).toBeTruthy();
  });

  it('says that an agent may start at once when the workspace gives tasks to agents by itself', async () => {
    await open({ proposals: [aProposal()] });
    await unfold();
    expect(says()).not.toContain('may start');
    const workspace = useOpenWorkspaceStore();
    workspace.state = { ...workspace.state, automation: { ...workspace.state?.automation, autoimplement: true } } as never;
    await settle();
    expect(says()).toContain('The task may start automatically');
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
    await press('Create spec');
    expect(draft()).toBe('Write a spec with the title “Add a search”.\n\nAdd a search to the **list**.');
  });

  it('is asked for a spec also when the agent proposed a task', async () => {
    await open({ proposals: [aProposal()] });
    await unfold();
    await press('Create spec');
    expect(draft()).toContain('Write a spec with the title “Add a search”.');
  });
});

describe('what became of it', () => {
  const way = (over: object) => ({ repository: 'tally', folder: '/code/tally', branch: 'main', pull: null, stages: [], ...over });

  it('says where the work of a task is', async () => {
    await open({ proposals: [aProposal({ task: 't1' }), aProposal({ id: 'p2', title: 'New logo', task: 't2' })] }, {
      'GET /tasks/t1': aTask({ id: 't1', title: 'Add a search', status: 'done', branch_name: 'task/t1' }),
      'GET /tasks/t2': aTask({ id: 't2', title: 'New logo', status: 'done', branch_name: 'task/t2' }),
      'GET /tasks/t1/shipping': { ways: [way({ stages: [{ name: 'branch', state: 'done' }, { name: 'released', state: 'done', of: 'v0.8.0' }] })] },
      'GET /tasks/t2/shipping': { ways: [way({ stages: [{ name: 'branch', state: 'done' }, { name: 'released', state: 'waiting' }] })] },
    });
    expect(says('Add a search')).toBe('Add a searchReleased in v0.8.0');
    expect(says('New logo')).toBe('New logoOn main');
  });

  it('names the spec that was written, with its state', async () => {
    await open({ proposals: [aProposal({ kind: 'spec', spec: { kind: 'spec', id: 'local/search.md', folder: '/w/app', title: 'Add a search' } })] }, {
      'GET /specs/tree': specTree(aSpec('local/search.md', { title: 'Add a search' })),
    });
    expect(control('Add a search', item()!).getAttribute('href')).toContain('search.md');
    expect(() => control(/^Create/, item()!)).toThrow();
  });
});
