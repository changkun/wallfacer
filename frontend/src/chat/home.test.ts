import { beforeEach, describe, expect, it } from 'vitest';
import { aChat, message, serveChats } from '../../tests/chat';
import { settingsWith } from '../../tests/models';
import { control, field, openWorkspace, press, settle, show, stores, textsIn } from '../../tests/page';
import type { Task } from '../api/types';
import { aTask, toTask } from '../../tests/task';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import ChatPage from './ChatPage.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});
const section = (title: string) => document.querySelector(`section[aria-label="${title}"]`);
const listed = (title: string) => [...section(title)?.querySelectorAll('a') ?? []].map((a) => textsIn(a));
const isBefore = (one: Element, other: Element) => !!(one.compareDocumentPosition(other) & Node.DOCUMENT_POSITION_FOLLOWING);

describe('a new chat', () => {
  it('is the field, then the tasks that need the person, each with why, then those at work', async () => {
    serveChats([]);
    const hooks = [{ id: 'h', name: 'Every command is documented', moment: 'done', outcome: 'failed', ended: '2026-03-02T10:00:00Z' }] as never;
    useTaskStore().replace([
      aTask({ id: 'w', title: 'Export', status: 'waiting', updated_at: '2026-03-02T10:00:00Z' }),
      aTask({ id: 'f', title: 'Hours', status: 'failed', failure_category: 'agent_error', updated_at: '2026-03-01T10:00:00Z' }),
      aTask({ id: 'c', title: 'Docs', status: 'waiting', hooks, updated_at: '2026-03-03T10:00:00Z' }),
      aTask({ id: 'n', title: 'Names', status: 'waiting', result: 'I found two.\n\nWhich one do you mean?', updated_at: '2026-03-04T10:00:00Z' }),
      aTask({ id: 'r', title: 'Sign out', status: 'in_progress', steps: [{ name: 'Write the code', started: new Date(Date.now() - 125_000).toISOString() }] as never }),
      aTask({ id: 'b', title: 'Later', status: 'backlog' }),
      aTask({ id: 'q', title: 'Asks another task', status: 'waiting', asked: [{ kind: 'task', id: 'r' }] as never }),
    ]);
    const { router } = await show(ChatPage, { pinia, at: '/chat' });
    expect(listed('Waiting')).toEqual([
      expect.stringMatching(/^Hours Agent error · /), expect.stringMatching(/^Export Ready to review · /), expect.stringMatching(/^Docs “Every command is documented” failed · /),
      expect.stringMatching(/^Names Which one do you mean\? · /),
    ]);
    expect(listed('Running')).toEqual(['Sign out Write the code 2m']);
    expect(isBefore(field('Message'), section('Waiting')!) && isBefore(section('Waiting')!, section('Running')!)).toBe(true);
    await press(/^Sign out/);
    expect(router.currentRoute.value.fullPath).toBe('/board?task=r');
  });

  it('has the next step of a task at its row, as its card has', async () => {
    const task = aTask({ id: 'f', title: 'Hours', status: 'failed', session_id: 's', worktree_paths: { '/srv/app': '/w/app' } });
    const server = serveChats([], { 'POST /tasks/f/resume': { ...task, status: 'in_progress' } });
    useTaskStore().replace([task]);
    const { router } = await show(ChatPage, { pinia, at: '/chat' });
    await press('Resume “Hours”');
    expect(server.calls.map((c) => c.call)).toContain('POST /tasks/f/resume');
    expect(router.currentRoute.value.fullPath).toBe('/chat');
  });

  it('has no step at the row of a task that is paused, which says so', async () => {
    openWorkspace();
    serveChats([]);
    useTaskStore().replace([aTask({ id: 'p', title: 'Export', status: 'waiting', session_id: 's', alone: 5, inbox: [toTask('m1', 'Is it Find now?', { from: { kind: 'task', task: 't2' }, asks: true })] })]);
    await show(ChatPage, { pinia, at: '/chat' });
    expect(listed('Waiting')).toEqual([expect.stringMatching(/^Export Paused after 5 turns · /)]);
    expect(() => control(/“Export”$/)).toThrow();
  });

  it('shows at most four of a kind, and a way to the others', async () => {
    serveChats([]);
    useTaskStore().replace(['1', '2', '3', '4', '5'].map((id) => aTask({ id, title: `Task ${id}`, status: 'waiting' })));
    await show(ChatPage, { pinia, at: '/chat' });
    expect(listed('Waiting')).toHaveLength(4);
    expect(listed('Waiting').at(-1)).toBe('2 more');
  });

  it('has ways to begin below the field when there is no work; a chat has neither', async () => {
    const server = serveChats([aChat('a')]);
    server.state.messages.a = [message('user', 'Hello')];
    useTaskStore().replace([aTask({ id: 'w', title: 'Export', status: 'waiting' })]);
    await show(ChatPage, { pinia, at: '/chat' });
    expect(listed('Waiting')).toEqual([]);
    await press('New chat');
    expect(listed('Waiting')).toHaveLength(1);
    useTaskStore().replace([]);
    await settle();
    expect(isBefore(field('Message'), control('Explain project'))).toBe(true);
  });

  it('comes first after an hour, and not the chat that was open last', async () => {
    const opened = async (minutes: number) => {
      document.body.replaceChildren();
      localStorage.clear();
      const server = serveChats([aChat('a', 'Rail', { updated: new Date(Date.now() - minutes * 60_000).toISOString() })]);
      server.state.messages.a = [message('user', 'Hello')];
      await show(ChatPage, { pinia: stores(), at: '/chat' });
      return document.body.textContent!.includes('What should we work on?') ? 'a new one' : textsIn(document.querySelector('.title h2')!);
    };
    expect(await opened(70)).toBe('a new one');
    expect(await opened(50)).toBe('Rail');
  });
});

describe('the list of the chats', () => {
  const rows = () => [...document.querySelectorAll('[data-chat]')].map((row) => textsIn(row));
  it('has a line for each chat, whose tooltip and mark say what came of it', async () => {
    serveChats([aChat('a', 'Rail'), aChat('b', 'Export'), aChat('c', 'Docs'), aChat('d', 'Hello')]);
    const made = (chat: string, id: string, status: Task['status']) => aTask({ id, status, from_chat: { chat, proposal: id } });
    useTaskStore().replace([
      made('a', '1', 'waiting'), made('a', '2', 'in_progress'), made('a', '3', 'done'), made('b', '4', 'in_progress'), made('b', '5', 'backlog'), made('c', '6', 'done'),
    ]);
    await show(ChatPage, { pinia, at: '/chat' });
    expect(rows()).toEqual(['Rail 3 tasks, 1 waiting', 'Export 2 tasks, 1 running', 'Docs 1 task done', 'Hello']);
    const names = [...document.querySelectorAll('[data-chat] > button')];
    expect(names.map((b) => (b as HTMLElement).title.split('\n')[1]).slice(0, 3)).toEqual(['3 tasks, 1 waiting', '2 tasks, 1 running', '1 task done']);
    expect(names.map((b) => !!b.querySelector('.chats__dot'))).toEqual([true, false, false, false]);
  });
});
