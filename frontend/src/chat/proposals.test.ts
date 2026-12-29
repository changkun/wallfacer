import { beforeEach, describe, expect, it, vi } from 'vitest';
import { aChat, message, said, serveChats } from '../../tests/chat';
import { settingsWith } from '../../tests/models';
import { control, field, fill, press, Refusal, settle, show, stores, type Answers } from '../../tests/page';
import type { ChatChange, Task } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useToastStore } from '../ui/toast';
import ChatPage from './ChatPage.vue';
import { partsOf, partsSoFar, type Part } from './proposals';

const block = (title: string, text: string, fence = '````') => `${fence}task ${title}\n${text}\n${fence}`;
const change = (title: string, text: string, line: number, over: Partial<ChatChange> = {}): ChatChange =>
  ({ id: title.replaceAll(' ', '-'), kind: 'task', title, text, line, lines: text.split('\n').length + 2, ...over });
const kinds = (parts: Part[]) => parts.map((p) => (p.kind === 'text' ? p.text.trim() : p.kind === 'task' ? p.task.title : p.kind));

describe('an answer with proposals', () => {
  it('has each task where the agent wrote it', () => {
    const answer = `Two things.\n\n${block('One', 'See `a.go:3`.\n\nRun the tests.')}\n\nAnd:\n${block('Two', 'b')}\n${block('Three', 'c')}\n--- comment 2\nYes.`;
    const changes = [change('One', 'See `a.go:3`.\n\nRun the tests.', 2), change('Two', 'b', 9), change('Three', 'c', 12)];
    expect(kinds(partsOf(answer, changes))).toEqual(['Two things.', 'One', 'And:', 'Two', 'Three', '**Comment 2**\n\nYes.']);
  });

  it('has the last one when its block has no end', () => {
    expect(kinds(partsOf('First.\n```task Do it\nwell', [change('Do it', 'well', 1, { lines: 2 })]))).toEqual(['First.', 'Do it']);
  });
});

describe('an answer that is being written', () => {
  it('has a line in the place of what it asks for', () => {
    expect(kinds(partsSoFar(`One:\n${block('A', 'x')}\n${block('B', 'y')}\nThen:\n\`\`\`board\nstart 1a2b3c4d\n\`\`\`\nLast.`))).toEqual(['One:', 'writing', 'Then:', 'writing', 'Last.']);
    expect(kinds(partsSoFar('One:\n````task A\nDo'))).toEqual(['One:', 'writing']);
  });

  it('keeps a block that only shows how a proposal is written, and all other code', () => {
    const shown = `Write:\n\n\`\`\`\`\`md\n${block('Example', 'x')}\n\`\`\`\`\`\n\n\`\`\`go\nx := 1\n\`\`\``;
    expect(kinds(partsSoFar(shown))).toEqual([shown]);
  });
});

describe('a proposed task', () => {
  let pinia: ReturnType<typeof stores>;
  beforeEach(() => {
    pinia = stores();
    useConfigStore().server = settingsWith();
  });
  const answer = `This is wrong.\n\n${block('Reject an empty title', 'It is accepted in `spec.go:12`.')}`;
  const proposed = change('Reject an empty title', 'It is accepted in `spec.go:12`.', 2);
  const proposal = proposed.id;
  const made = (over: Partial<Task> = {}): Task => ({
    id: 't1', title: 'Reject an empty title', prompt: 'p', status: 'backlog', position: 0, from_chat: { chat: 'a', proposal }, ...over,
  } as Task);
  const row = () => document.querySelector('.proposed')!;

  const DO = 'POST /agent/sessions/{id}/changes/{change}';
  const done = (over: Partial<Task> = {}) => ({ change: { ...proposed, state: 'done', task: 't1' }, task: made(over) });

  async function open<Call extends string>(answers?: Answers<Call>, over: Partial<ChatChange> = {}) {
    const server = serveChats([aChat('a')], answers);
    server.state.messages.a = [message('user', 'Look'), message('assistant', answer, { changes: [{ ...proposed, ...over }] })];
    const page = await show(ChatPage, { pinia, at: '/chat' });
    return { server, page };
  }

  it('is made and started by one press, and then shows how it is', async () => {
    const { server } = await open({ [DO]: done({ status: 'in_progress' }) });
    expect(row().textContent).toContain('Reject an empty title');
    expect(row().querySelector('details')!.open).toBe(false);
    await press('Start');
    expect(server.sent(`POST /agent/sessions/a/changes/${proposal}`)).toEqual([{ start: true }]);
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
    await open({ [DO]: done({ queued_at: '2026-12-25T10:00:00Z' }) });
    await press('Start');
    expect(row().textContent).toContain('Starts next');
    expect(useToastStore().toasts).toEqual([]);
  });

  it('can wait on the board', async () => {
    const { server } = await open({ [DO]: done() });
    await press('Add');
    expect(row().textContent).toContain('Backlog');
    expect(server.sent(`POST /agent/sessions/a/changes/${proposal}`)).toEqual([{ start: false }]);
  });

  it('is offered again when it was not made, or was deleted', async () => {
    await open({ [DO]: new Refusal(500, 'The disk is full.') });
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

  it('has no button when it is not possible', async () => {
    await open({}, { state: 'refused', why: 'The tasks would wait for each other.' });
    expect(row().textContent).toContain('Not possible');
    expect(document.querySelector('[title="The tasks would wait for each other."]')).not.toBeNull();
    expect(() => control('Start')).toThrow();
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
    await vi.waitFor(() => expect(document.body.textContent).toContain('Writing changes…'));
    expect(document.querySelectorAll('.proposed')).toHaveLength(1);
    await server.finish(`${partial}\n\`\`\`\``, { changes: [change('Close the file', 'It stays open.', 1)] });
    expect([...document.querySelectorAll('.proposed')].map((p) => p.querySelector('summary span')!.textContent)).toEqual(['Reject an empty title', 'Close the file']);
  });

  it('comes after a place that opens in the editor', async () => {
    const server = serveChats([aChat('a')]);
    server.state.messages.a = [message('user', 'Look'), message('assistant', 'It is in `lib/spec.go:12`, not in `make test`.')];
    const { router } = await show(ChatPage, { pinia, at: '/chat' });
    await press('lib/spec.go:12');
    expect(router.currentRoute.value.path).toBe('/files');
    expect(router.currentRoute.value.query).toEqual({ file: '/srv/app/lib/spec.go', line: '12' });
    expect(document.querySelectorAll('[data-place]')).toHaveLength(1);
  });
});
