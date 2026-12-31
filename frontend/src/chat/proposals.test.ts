import { beforeEach, describe, expect, it, vi } from 'vitest';
import { aChat, message, said, serveChats } from '../../tests/chat';
import { ChatsPage } from '../../tests/chatsPage';
import { settingsWith } from '../../tests/models';
import { control, field, fill, press, Refusal, settle, show, stores, type Answers } from '../../tests/page';
import type { Task } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useToastStore } from '../ui/toast';
import { partsOf } from './proposals';

const block = (title: string, text: string, fence = '````') => `${fence}task ${title}\n${text}\n${fence}`;
const kinds = (answer: string, live = false) => partsOf(answer, live).map((p) => (p.kind === 'text' ? p.text.trim() : p.kind === 'task' ? p.task : p.kind));

describe('an answer with proposals', () => {
  it('is divided into its text and its tasks', () => {
    expect(kinds(`Two things.\n\n${block('Reject an empty title', 'See `a.go:3`.\n\n```go\nx := 1\n```\n\nRun the tests.')}\n\nAnd:\n${block('**Close the file**', 'b')}\n`)).toEqual([
      'Two things.',
      { title: 'Reject an empty title', text: 'See `a.go:3`.\n\n```go\nx := 1\n```\n\nRun the tests.', id: expect.stringMatching(/^[0-9a-f]{16}$/) },
      'And:',
      { title: 'Close the file', text: 'b', id: expect.any(String) },
    ]);
  });

  it('keeps a block that only shows how a proposal is written', () => {
    const shown = `Write:\n\n\`\`\`\`\`md\n${block('Example', 'x')}\n\`\`\`\`\``;
    expect(kinds(shown)).toEqual([shown]);
  });

  it('takes a block of a list, and one without a title or an end', () => {
    expect(kinds('1. First\n   ````task A\n   Do it\n   ```` \n2. Second')).toEqual(['1. First', { title: 'A', text: 'Do it', id: expect.any(String) }, '2. Second']);
    expect(kinds('```task\nDo it\nwell')).toEqual([{ title: 'Do it', text: 'Do it\nwell', id: expect.any(String) }]);
  });

  it('waits for the end of a block that is being written', () => {
    expect(kinds('One:\n````task A\nDo', true)).toEqual(['One:', 'writing']);
  });

  it('gives the same proposal the same name', () => {
    const [a, b, c] = [block('A', 'x'), block('A', 'x', '```'), block('A', 'y')].map((t) => (partsOf(t)[0] as { task: { id: string } }).task.id);
    expect(a).toBe(b);
    expect(a).not.toBe(c);
  });
});

describe('a proposed task', () => {
  let pinia: ReturnType<typeof stores>;
  beforeEach(() => {
    pinia = stores();
    useConfigStore().server = settingsWith();
  });
  const answer = `This is wrong.\n\n${block('Reject an empty title', 'It is accepted in `spec.go:12`.')}`;
  const { id: proposal } = (partsOf(answer)[1] as { task: { id: string } }).task;
  const made = (over: Partial<Task> = {}): Task => ({
    id: 't1', title: 'Reject an empty title', prompt: 'p', status: 'backlog', position: 0, from_chat: { chat: 'a', proposal }, ...over,
  } as Task);
  const row = () => document.querySelector('.proposed')!;

  async function open<Call extends string>(answers?: Answers<Call>) {
    const server = serveChats([aChat('a')], answers);
    server.state.messages.a = [message('user', 'Look'), message('assistant', answer)];
    const page = await show(ChatsPage, { pinia, at: '/projects/first' });
    return { server, page };
  }

  it('is made and started by one press, and then shows how it is', async () => {
    const { server } = await open({ 'POST /tasks': made({ status: 'in_progress' }) });
    expect(row().textContent).toContain('Reject an empty title');
    expect(row().querySelector('details')!.open).toBe(false);
    await press('Start');
    expect(server.sent('POST /tasks')).toEqual([{
      title: 'Reject an empty title', prompt: 'It is accepted in `spec.go:12`.', from_chat: { chat: 'a', proposal }, start: true,
    }]);
    expect(row().textContent).toContain('Running');
    expect(row().querySelector('a')!.getAttribute('href')).toBe('/board?task=t1');
    expect(document.activeElement).toBe(row().querySelector('a'));
    expect(() => control('Start')).toThrow();
    useTaskStore().put(made({ status: 'waiting' }));
    await settle();
    expect(row().textContent).toContain('Waiting');
  });

  it('is no main button, because several can stand below each other', async () => {
    await open({});
    expect(control('Start').className).toBe('btn quiet lead');
  });

  it('starts next when there is no room for it now', async () => {
    await open({ 'POST /tasks': made({ queued_at: '2026-12-25T10:00:00Z' }) });
    await press('Start');
    expect(row().textContent).toContain('Starts next');
    expect(useToastStore().toasts).toEqual([]);
  });

  it('can wait on the board', async () => {
    const { server } = await open({ 'POST /tasks': made() });
    await press('Add');
    expect(row().textContent).toContain('Backlog');
    expect(server.sent('POST /tasks')).toEqual([expect.not.objectContaining({ start: true })]);
  });

  it('is offered again when it was not made, or was deleted', async () => {
    await open({ 'POST /tasks': new Refusal(500, 'The disk is full.') });
    await press('Start');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The task was not created. The disk is full.']);
    expect(control('Start').hasAttribute('disabled')).toBe(false);
    useTaskStore().put(made());
    await settle();
    expect(() => control('Start')).toThrow();
    useTaskStore().remove('t1');
    await settle();
    expect(control('Start')).toBeTruthy();
  });

  it('is known when it is off the board', async () => {
    await open({ 'GET /tasks': (_: unknown, url: URL) => (url.searchParams.get('chat') === 'a' ? [made({ status: 'done', archived: true })] : []) });
    expect(row().textContent).toContain('Done');
  });

  it('is not shown before its text is complete', async () => {
    const { server } = await open();
    await fill(field('Message'), 'And now?');
    await press('Send');
    const partial = `One thing.\n${block('Close the file', 'It stays open.').slice(0, -5)}`;
    await server.print(said(partial));
    await vi.waitFor(() => expect(document.body.textContent).toContain('Writing a task…'));
    expect(document.querySelectorAll('.proposed')).toHaveLength(1);
    await server.finish(`${partial}\n\`\`\`\``);
    expect([...document.querySelectorAll('.proposed')].map((p) => p.querySelector('summary')!.textContent!.replace(/(Add|Start)\s*/g, '').trim())).toEqual(['TaskReject an empty title', 'TaskClose the file']);
  });

  it('comes after a place that opens in the editor', async () => {
    const server = serveChats([aChat('a')]);
    server.state.messages.a = [message('user', 'Look'), message('assistant', 'It is in `lib/spec.go:12`, not in `make test`.')];
    const { router } = await show(ChatsPage, { pinia, at: '/projects/first' });
    await press('lib/spec.go:12');
    expect(router.currentRoute.value.path).toBe('/files');
    expect(router.currentRoute.value.query).toEqual({ file: '/srv/app/lib/spec.go', line: '12' });
    expect(document.querySelectorAll('[data-place]')).toHaveLength(1);
  });
});
