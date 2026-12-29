// The chips of what a text names, in a chat and in any other text.
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Task } from '../api/types';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { aChat, message, said, serveChats, specTree } from '../../tests/chat';
import { settingsWith } from '../../tests/models';
import { field, fill, key, press, Refusal, serve, settle, show, stores, textIn, wordsOf } from '../../tests/page';
import { aSpec } from '../../tests/specs';
import { aTask } from '../../tests/task';
import { useConfigStore } from '../stores/config';
import MarkdownFile from '../files/MarkdownFile.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import ChatPage from './ChatPage.vue';

const ID = '1a2b3c4d-1111-4111-8111-111111111111';
const task = (over: Partial<Task> = {}) => aTask({ id: ID, title: 'Export the week as CSV', status: 'in_progress', ...over });

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const state = (chip: Element) => chip.querySelector('[role="img"]')?.getAttribute('aria-label') ?? '';
const nameIn = (chip: Element) => { const c = chip.cloneNode(true) as Element; c.querySelector('svg')?.remove(); return wordsOf(c); };
/** What stands as a chip on the page: the state, and the words. */
const chips = () => [...document.querySelectorAll('a')].map((a) => [state(a), nameIn(a)]);

async function write(text: string, tasks: Task[], answers = {}) {
  const server = serve({ 'GET /specs/tree': specTree(aSpec('specs/export.md', { title: 'Export', status: 'validated' })) }, answers);
  useTaskStore().replace(tasks);
  return { ...await show(MarkdownText, { pinia, props: { text } }), server };
}

describe('a task in a text', () => {
  it('has its title and its state as they are now, and a press opens it', async () => {
    const { host, router } = await write('It is [the export](task:1a2b3c4d), or by its whole ID [this](task:1a2b3c4d-1111-4111-8111-111111111111).', [task()]);
    expect(chips()).toEqual([['Running', 'Export the week as CSV'], ['Running', 'Export the week as CSV']]);
    useTaskStore().put(task({ title: 'Export a week', status: 'waiting' }));
    await settle();
    expect(chips()).toEqual([['Waiting', 'Export a week'], ['Waiting', 'Export a week']]);
    expect(nameIn(host)).toContain('It is Export a week, or by');
    host.querySelector('a')!.click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe(`/board?task=${ID}`);
  });

  it('says when it begins, while that is planned', async () => {
    const at = new Date(new Date().getFullYear() + 1, 0, 1, 9).toISOString();
    await write('Then [the report](task:1a2b3c4d).', [task({ status: 'backlog', scheduled_at: at })]);
    expect(chips()).toEqual([['Backlog', expect.stringMatching(/^Export the week as CSV ?Jan 1, \d{4}, 9:00 AM$|^Export the week as CSV ?Jan 1.*9:00/)]]);
    useTaskStore().put(task({ status: 'in_progress', scheduled_at: at }));
    await settle();
    expect(chips()).toEqual([['Running', 'Export the week as CSV']]);
  });

  it('is asked for when it is not on the board, and is its words when nobody knows it', async () => {
    const { host, server } = await write('See [the export](task:1a2b3c4d), [the other](task:99999999) and [the third](task:88888888).', [], {
      'GET /tasks/1a2b3c4d': task({ archived: true, status: 'done' }),
      'GET /tasks/99999999': new Refusal(404, 'There is no such task.'),
      'GET /tasks/88888888': new Refusal(500, 'The disk is full.'),
    });
    expect(chips()).toEqual([['Done', 'Export the week as CSV']]);
    expect(nameIn(host)).toBe('See Export the week as CSV, the other and the third.');
    expect([...host.querySelectorAll('[data-named]')].map((place) => place.children.length)).toEqual([1, 0, 0]);
    expect(server.calls.filter((c) => c.call.startsWith('GET /tasks/'))).toHaveLength(3);
  });

  it('is its words once it is deleted', async () => {
    const { host } = await write('See [the export](task:1a2b3c4d).', [task()]);
    useTaskStore().remove(ID);
    await settle();
    expect([chips(), wordsOf(host)]).toEqual([[], 'See the export.']);
  });
});

it('shows a spec with its state, and a press opens it', async () => {
  const { host } = await write('Read [it](spec:specs/export.md), not [that](spec:specs/gone.md).', []);
  expect(chips()).toEqual([['Validated', 'Export']]);
  expect(nameIn(host)).toBe('Read Export, not that.');
  useSpecStore().applyTree(specTree(aSpec('specs/export.md', { title: 'Export', status: 'complete' })));
  await settle();
  expect(chips()).toEqual([['Complete', 'Export']]);
  await press(/Export/);
});

it('makes a link of nothing else that begins so', async () => {
  const text = [
    '[a](task:javascript:alert(1))', '[b](spec:javascript:alert(1).md)', '[c](task:1a2b3c4d?x=1)', '[d](TASK:1a2b3c4d)', '[e](spec:../secret.md)',
    '[f](spec:/etc/a.md)', '[g](spec:https://example.com/a.md)', '[h](spec:specs/%2e%2e/a.md)', '[i](task:1a2b3c4)',
  ].join(' ');
  const { host, server } = await write(text, [task()]);
  expect(host.querySelectorAll('a, [data-named]')).toHaveLength(0);
  expect(wordsOf(host)).toBe('a b c d e f g h i');
  expect(server.calls).toEqual([]);
});

it('asks nothing of the server for an address that a file has put into its HTML', async () => {
  const server = serve({}, {});
  useTaskStore().replace([]);
  await show(MarkdownFile, { pinia, props: { text: '<span data-named="task:../config">a</span> <span data-named="javascript:alert(1)">b</span>', folder: '/w', path: 'a.md' } });
  expect([server.calls, chips(), wordsOf(document.body)]).toEqual([[], [], 'a b']);
});

describe('in a chat', () => {
  const inLog = () => [...document.querySelectorAll('[role="log"] a')].map((a) => [state(a), nameIn(a)]);
  async function chat() {
    useConfigStore().server = settingsWith();
    const server = serveChats([aChat('a')], { 'GET /tasks': [task()] });
    server.state.messages.a = [message('user', 'How is [the export](task:1a2b3c4d)?')];
    useTaskStore().replace([task()]);
    await show(ChatPage, { pinia, at: '/chat' });
    return server;
  }

  it('stands in the message of a person as well', async () => {
    await chat();
    expect(inLog()).toEqual([['Running', 'Export the week as CSV']]);
  });

  it.each(['[the ex', '[the export]', '[the export](task:1a2b', '[the export](<spec:specs/a b'])('has no half of a link in an answer that is being written: %s', async (half) => {
    const server = await chat();
    await fill(field('Message'), 'And now?');
    await key(field('Message'), 'Enter');
    const answer = () => wordsOf(document.querySelector('[aria-label="Answer"]')!);
    await server.print(said(`It waits, see ${half}`));
    await vi.waitFor(() => expect(answer()).toContain('It waits, see'));
    expect(answer()).not.toMatch(/[[\]]|the ex/);
    // What only looks like one is there once the answer is whole.
    await server.finish(`It waits, see ${half}`);
    await vi.waitFor(() => expect(answer()).toContain('[the ex'));
  });

  it('is there as soon as the link is whole', async () => {
    const server = await chat();
    await fill(field('Message'), 'And now?');
    await key(field('Message'), 'Enter');
    await server.print(said('It waits, see [the export](task:1a2b3c4d)'));
    await vi.waitFor(() => expect(inLog()).toHaveLength(2));
  });
});

describe('after "@"', () => {
  const box = () => field('Message');
  /** What the list offers: the headings, and below each the names. */
  const offered = () => [...document.querySelectorAll('[role="listbox"] > li')].map((li) => (li.role === 'option' ? li.querySelector('b')!.textContent! : `${wordsOf(li)}:`));
  const DAY = 86_400_000;
  const at = (days: number) => new Date(Date.now() - days * DAY).toISOString();
  const TASKS = [
    task({ updated_at: at(3) }),
    aTask({ id: '2a2b3c4d-1111-4111-8111-111111111111', title: 'Weekly export', status: 'done', updated_at: at(0) }),
    aTask({ id: '3a2b3c4d-1111-4111-8111-111111111111', title: 'Sign in [again]', status: 'waiting', updated_at: at(1) }),
    aTask({ id: '3a2b3c4d-2222-4111-8111-111111111111', title: 'Rate limit', status: 'waiting', updated_at: at(2) }),
  ];
  async function chat() {
    useConfigStore().server = settingsWith();
    const server = serveChats([aChat('a')], {
      'GET /files': { files: ['app/export.go', 'app/rail.go'] },
      'GET /specs/tree': specTree(aSpec('specs/my export.md', { title: 'Export format', status: 'validated' }), aSpec('specs/old.md', { title: 'Old export', status: 'archived' })),
    });
    useTaskStore().replace(TASKS);
    await show(ChatPage, { pinia, at: '/chat' });
    return server;
  }
  const inField = () => [...box().querySelectorAll('.mention')].map((chip) => [state(chip), nameIn(chip)]);

  it('finds tasks, specs and files, the most likely kind first', async () => {
    await chat();
    await fill(box(), 'See @exp');
    expect(offered()).toEqual(['Tasks:', 'Export the week as CSV', 'Weekly export', 'Specs:', 'Export format', 'Files:', 'export.go']);
    await fill(box(), 'See @rail');
    expect(offered()).toEqual(['Files:', 'rail.go']);
    await fill(box(), 'See @');
    expect(offered().slice(0, 5)).toEqual(['Tasks:', 'Sign in [again]', 'Rate limit', 'Export the week as CSV', 'Weekly export']);
  });

  it('finds a title by several of its words, and nothing in a sentence that goes on', async () => {
    await chat();
    await fill(box(), 'See @csv week');
    expect(offered()).toEqual(['Tasks:', 'Export the week as CSV']);
    await fill(box(), 'See @csv and tell me');
    expect(offered()).toEqual([]);
    await fill(box(), 'See @he wes'); // letters that are in the title by chance
    expect(offered()).toEqual([]);
    await fill(box(), 'See @app/export.go the week');
    expect(offered()).toEqual([]);
  });

  it('writes the link, which the field shows as the chip, and sends it', async () => {
    const server = await chat();
    await fill(box(), 'Go on with @csv');
    await key(box(), 'Tab');
    expect(inField()).toEqual([['Running', 'Export the week as CSV']]);
    expect(offered()).toEqual([]);
    useTaskStore().put(task({ title: 'Export a week', status: 'failed' }));
    await settle();
    expect(inField()).toEqual([['Failed', 'Export a week']]);
    await key(box(), 'Enter');
    expect(server.posted()).toMatchObject([{ message: 'Go on with [Export the week as CSV](task:1a2b3c4d)' }]);
  });

  it('writes an address that is read again, whatever the title and the path have in them', async () => {
    const server = await chat();
    await fill(box(), '@sign');
    await key(box(), 'Tab');
    await press('Send');
    await fill(box(), '@format');
    await key(box(), 'Tab');
    expect(inField()).toEqual([['Validated', 'Export format']]);
    await press('Send');
    expect(server.posted().map((m) => m.message)).toEqual([
      '[Sign in \\[again\\]](task:3a2b3c4d-1111-4111-8111-111111111111)', // another task has the same short ID
      '[Export format](<spec:specs/my export.md>)',
    ]);
  });

  it('is deleted as one', async () => {
    await chat();
    await fill(box(), '[A](task:1a2b3c4d)');
    expect(inField()).toHaveLength(1);
    await key(box(), 'Backspace');
    expect(textIn(box())).toBe('');
  });
});
