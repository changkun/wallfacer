import { beforeEach, describe, expect, it } from 'vitest';
import { aChat, message, serveChats } from '../../tests/chat';
import { settingsWith } from '../../tests/models';
import { press, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import ChatPage from './ChatPage.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});
const listed = (title: string) => [...document.querySelectorAll(`section[aria-label="${title}"] a`)].map((a) => a.textContent!.replace(/\s+/g, ' ').trim());

describe('below the field of a new chat', () => {
  it('are the tasks that need the person and those at work, and a press opens one', async () => {
    serveChats([aChat('a')]);
    useTaskStore().tasks = [
      aTask({ id: 'w', title: 'Export', status: 'waiting', updated_at: '2026-03-02T10:00:00Z' }),
      aTask({ id: 'f', title: 'Hours', status: 'failed', failure_category: 'agent_error', updated_at: '2026-03-01T10:00:00Z' }),
      aTask({ id: 'r', title: 'Sign out', status: 'in_progress' }), aTask({ id: 'b', title: 'Later', status: 'backlog' }),
      aTask({ id: 'q', title: 'Asks another task', status: 'waiting', asked: [{ kind: 'task', id: 'r' }] as never }),
    ];
    const { router } = await show(ChatPage, { pinia, at: '/chat' });
    expect(listed('Waiting for you').map((t) => /^(Hours|Export)/.exec(t)?.[0])).toEqual(['Hours', 'Export']);
    expect(listed('Waiting for you')[1]).toContain('Ready to review');
    expect(listed('Running')).toHaveLength(1);
    await press(/^Sign out/);
    expect(router.currentRoute.value.fullPath).toBe('/board?task=r');
  });

  it('are at most four of a kind, and a way to the others', async () => {
    serveChats([aChat('a')]);
    useTaskStore().tasks = ['1', '2', '3', '4', '5'].map((id) => aTask({ id, title: `Task ${id}`, status: 'waiting' }));
    await show(ChatPage, { pinia, at: '/chat' });
    expect(listed('Waiting for you')).toHaveLength(4);
    expect(listed('Waiting for you').at(-1)).toBe('2 more');
  });

  it('are ways to begin when there is no work, and nothing once something was said', async () => {
    const server = serveChats([aChat('a')]);
    server.state.messages.a = [message('user', 'Hello')];
    useTaskStore().tasks = [aTask({ id: 'w', title: 'Export', status: 'waiting' })];
    await show(ChatPage, { pinia, at: '/chat' });
    expect(listed('Waiting for you')).toEqual([]);
    await press('New chat');
    expect(listed('Waiting for you')).toHaveLength(1);
    useTaskStore().tasks = [];
    await settle();
    expect(document.querySelector('.start')).not.toBeNull();
  });
});
