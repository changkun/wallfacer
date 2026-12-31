import { beforeEach, describe, expect, it, vi } from 'vitest';
import { aChat, message, said, serveChats } from '../../tests/chat';
import { ChatsPage } from '../../tests/chatsPage';
import { settingsWith } from '../../tests/models';
import { control, field, fill, press, Refusal, settle, show, stores, type Answers } from '../../tests/page';
import type { ChatChange, Task } from '../api/types';
import { useProjectsStore } from '../projects/projects';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useToastStore } from '../ui/toast';
import { partsOf, partsSoFar, type Part } from './changes';

const block = (title: string, text: string, fence = '````') => `${fence}task ${title}\n${text}\n${fence}`;
const aTask = (title: string, text: string, line: number, over: Partial<ChatChange> = {}): ChatChange =>
  ({ id: title.replaceAll(' ', '-'), kind: 'task', title, text, line, lines: text.split('\n').length + 2, ...over });
const kinds = (parts: Part[]) => parts.map((p) => (p.kind === 'text' ? p.text.trim() : p.kind === 'change' ? p.change.title : p.kind));

describe('an answer with changes of the board', () => {
  it('has each where the agent wrote it, and those of one block together', () => {
    const answer = `Two things.\n\n${block('One', 'See `a.go:3`.\n\nRun the tests.')}\n\nAnd:\n${block('Two', 'b')}\n\`\`\`board\nstart 1a2b3c4d\nstop 5e6f7a8b\n\`\`\`\n--- comment 2\nYes.`;
    const changes = [aTask('One', 'See `a.go:3`.\n\nRun the tests.', 2), aTask('Two', 'b', 9),
      aTask('Three', '', 12, { kind: 'start', lines: 4 }), aTask('Four', '', 12, { kind: 'stop', lines: 4 })];
    expect(kinds(partsOf(answer, changes))).toEqual(['Two things.', 'One', 'And:', 'Two', 'Three', 'Four', '**Comment 2**\n\nYes.']);
  });

  it('has the last one when its block has no end', () => {
    expect(kinds(partsOf('First.\n```task Do it\nwell', [aTask('Do it', 'well', 1, { lines: 2 })]))).toEqual(['First.', 'Do it']);
  });
});

describe('an answer that is being written', () => {
  it('has a line in the place of what it asks for', () => {
    expect(kinds(partsSoFar(`One:\n${block('A', 'x')}\n${block('B', 'y')}\nThen:\n\`\`\`board\nstart 1a2b3c4d\n\`\`\`\nLast.`))).toEqual(['One:', 'writing', 'Then:', 'writing', 'Last.']);
    expect(kinds(partsSoFar('One:\n````task A\nDo'))).toEqual(['One:', 'writing']);
  });

  it('keeps a block that only shows how a change is written, and all other code', () => {
    const shown = `Write:\n\n\`\`\`\`\`md\n${block('Example', 'x')}\n\`\`\`\`\`\n\n\`\`\`go\nx := 1\n\`\`\``;
    expect(kinds(partsSoFar(shown))).toEqual([shown]);
  });
});

const DO = 'POST /agent/sessions/{id}/changes/{change}';
const row = () => document.querySelector('.change')!;
let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});

/** Opens a chat whose agent has answered with changes. */
async function open<Call extends string>(answer: string, changes: ChatChange[], answers?: Answers<Call>) {
  const server = serveChats([aChat('a')], answers);
  server.state.messages.a = [message('user', 'Look'), message('assistant', answer, { changes })];
  const page = await show(ChatsPage, { pinia, at: '/projects/first' });
  return { server, page };
}

describe('a new task of an answer', () => {
  const answer = `This is wrong.\n\n${block('Reject an empty title', 'It is accepted in `spec.go:12`.')}`;
  const proposed = aTask('Reject an empty title', 'It is accepted in `spec.go:12`.', 2);
  const made = (over: Partial<Task> = {}): Task => ({
    id: 't1', title: 'Reject an empty title', prompt: 'p', status: 'backlog', position: 0, from_chat: { chat: 'a', proposal: proposed.id }, ...over,
  } as Task);
  const done = (over: Partial<Task> = {}) => ({ change: { ...proposed, state: 'done' as const, task: 't1' }, task: made(over) });
  const opened = <Call extends string>(answers?: Answers<Call>, over: Partial<ChatChange> = {}) => open(answer, [{ ...proposed, ...over }], answers);

  it('is made and started by one press, and then shows how it is', async () => {
    const { server } = await opened({ [DO]: done({ status: 'in_progress' }) });
    expect(row().textContent).toContain('Reject an empty title');
    expect(row().querySelector('details')!.open).toBe(false);
    await press('Start');
    expect(server.sent(`POST /agent/sessions/a/changes/${proposed.id}`)).toEqual([{ start: true }]);
    expect(row().textContent).toContain('Running');
    expect(row().querySelector('a')!.getAttribute('href')).toBe('/board?task=t1');
    expect(document.activeElement).toBe(row().querySelector('a'));
    expect(() => control('Start')).toThrow();
    useTaskStore().put(made({ status: 'waiting' }));
    await settle();
    expect(row().textContent).toContain('Waiting');
  });

  it('is no main button, because several can stand below each other', async () => {
    await opened({});
    expect(control('Start').className).toBe('btn quiet lead');
  });

  it.each([['queued_at', '2026-12-25T10:00:00Z', 'Starts next'], ['starts_when_ready', 'user', 'Starts later']])('says when it starts with %s', async (what, is, says) => {
    await opened({ [DO]: done({ [what]: is }) });
    await press('Start');
    expect(row().textContent).toContain(says);
    expect(useToastStore().toasts).toEqual([]);
  });

  it('can wait on the board', async () => {
    const { server } = await opened({ [DO]: done() });
    await press('Add');
    expect(row().textContent).toContain('Backlog');
    expect(server.sent(`POST /agent/sessions/a/changes/${proposed.id}`)).toEqual([undefined]);
  });

  it('is offered again when it was not made, or was deleted', async () => {
    await opened({ [DO]: new Refusal(500, 'The disk is full.') });
    await press('Start');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The board was not changed. The disk is full.']);
    expect(control('Start').hasAttribute('disabled')).toBe(false);
    useTaskStore().put(made());
    await settle();
    expect(() => control('Start')).toThrow();
    useTaskStore().remove('t1');
    await settle();
    expect(control('Start')).toBeTruthy();
  });

  it('says which task comes first', async () => {
    await opened({}, { after: [{ task: 't0', title: 'Close the file' }] });
    expect(row().querySelector('summary')!.textContent).toContain('after Close the file');
  });

  it('is known when it is off the board', async () => {
    await opened({ 'GET /tasks': (_: unknown, url: URL) => (url.searchParams.get('chat') === 'a' ? [made({ status: 'done', archived: true })] : []) }, { state: 'done', task: 't1' });
    expect(row().textContent).toContain('Done');
  });

  it('is not shown before its text is complete', async () => {
    const { server } = await opened();
    await fill(field('Message'), 'And now?');
    await press('Send');
    const partial = `One thing.\n${block('Close the file', 'It stays open.').slice(0, -5)}`;
    await server.print(said(partial));
    await vi.waitFor(() => expect(document.body.textContent).toContain('Writing changes…'));
    expect(document.querySelectorAll('.change')).toHaveLength(1);
    await server.finish(`${partial}\n\`\`\`\``, { changes: [aTask('Close the file', 'It stays open.', 1)] });
    expect([...document.querySelectorAll('.change__title')].map((title) => title.textContent!.trim())).toEqual(['Reject an empty title', 'Close the file']);
  });
});

describe('a change of a task', () => {
  const change = (over: Partial<ChatChange>): ChatChange => ({ id: 'c1', kind: 'start', line: 1, lines: 3, title: 'Export the week', task: 't1', ...over });
  const answer = 'Here.\n```board\nstart 1a2b3c4d\n```';

  it.each<[Partial<ChatChange>, string, string, string]>([
    [{ kind: 'start' }, 'Export the week', 'Start', 'Started'],
    [{ kind: 'message', text: 'Leave running entries out.' }, 'Export the week', 'Send', 'Sent'],
    [{ kind: 'after', after: [{ task: 't2', title: 'Close the file' }] }, 'Export the week after Close the file', 'Apply', 'Applied'],
    [{ kind: 'first' }, 'Export the week to the top of the backlog', 'Apply', 'Applied'],
    [{ kind: 'stop' }, 'Export the week', 'Stop', 'Stopped'],
    [{ kind: 'cancel' }, 'Export the week', 'Cancel task', 'Cancelled'],
  ])('%o is done by a press', async (over, says, button, after) => {
    const { server } = await open(answer, [change(over)], { [DO]: { change: { ...change(over), state: 'done' }, task: null } });
    expect(row().querySelector('.change__title')!.textContent!.trim()).toBe(says);
    expect(row().querySelector('.change__title a')!.getAttribute('href')).toBe('/board?task=t1');
    await press(button);
    expect(server.sent('POST /agent/sessions/a/changes/c1')).toHaveLength(1);
    expect(row().querySelector('.change__state')!.textContent).toBe(after);
    expect(row().querySelector('button')).toBeNull();
  });

  it('shows what a message says', async () => {
    await open(answer, [change({ kind: 'message', text: 'Leave running entries out.' })]);
    expect(row().querySelector('details')!.open).toBe(false);
    expect(row().querySelector('.change__text')!.textContent).toContain('Leave running entries out.');
  });

  it('has the reason in the place of a button when it is not possible', async () => {
    const why = 'There is no task 1a2b3c4d in this project.';
    await open(answer, [change({ title: '', state: 'refused', why }), change({ id: 'c2', kind: 'unread', title: '', task: '', text: 'merge 1a2b3c4d', state: 'refused', why: '“merge 1a2b3c4d” is none of start, message, after, first, stop and cancel.' })]);
    const [first, second] = document.querySelectorAll('.change');
    expect(first!.textContent).toContain('Not started');
    expect(first!.textContent).toContain(why);
    expect(second!.querySelector('.change__title')!.textContent!.trim()).toBe('merge 1a2b3c4d');
    expect(second!.textContent).toContain('Not possible');
    expect(document.querySelector('.change button')).toBeNull();
  });
});

describe('what the agent may do on the board', () => {
  const project = (over = {}) => ({ id: '', name: 'Export', goal: '', ...over });
  async function choice<Call extends string>(over = {}, answers?: Answers<Call>) {
    useProjectsStore().tell([project(over)]);
    const server = serveChats([aChat('a')], answers);
    await show(ChatsPage, { pinia, at: '/projects/first' });
    return server;
  }
  const button = () => document.querySelector<HTMLButtonElement>('[aria-label^="Board changes"]')!;

  it('is chosen for the project', async () => {
    const server = await choice({}, { 'PATCH /projects/{project}': project({ alone: true }) });
    expect(button().textContent).toContain('Ask first');
    button().click();
    await settle();
    await press(/^On its own/);
    expect(server.sent('PATCH /projects/first')).toEqual([{ alone: true }]);
    expect(button().textContent).toContain('On its own');
  });

  it('is to ask while a rule of the organization lets nothing start by itself', async () => {
    await choice({ alone: true, alone_held: 'Acme does not allow automatic starts.' });
    expect(button().textContent).toContain('Ask first');
    button().click();
    await settle();
    const option = [...document.querySelectorAll('[role="option"]')].find((o) => o.textContent!.includes('On its own'))!;
    expect(option.getAttribute('aria-disabled')).toBe('true');
    expect(option.textContent).toContain('Acme does not allow automatic starts.');
  });
});

it('a place in the code opens in the editor', async () => {
  const server = serveChats([aChat('a')]);
  server.state.messages.a = [message('user', 'Look'), message('assistant', 'It is in `lib/spec.go:12`, not in `make test`.')];
  const { router } = await show(ChatsPage, { pinia, at: '/projects/first' });
  await press('lib/spec.go:12');
  expect(router.currentRoute.value.path).toBe('/files');
  expect(router.currentRoute.value.query).toEqual({ file: '/srv/app/lib/spec.go', line: '12' });
  expect(document.querySelectorAll('[data-place]')).toHaveLength(1);
});
