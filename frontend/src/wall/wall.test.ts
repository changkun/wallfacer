import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { WallBrick } from '../api/types.gen';
import { aChat, message, serveChats } from '../../tests/chat';
import { settingsWith } from '../../tests/models';
import { alerts, press, Refusal, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import ChatPage from '../chat/ChatPage.vue';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';

const aBrick = (id: string, over: Partial<WallBrick> = {}): WallBrick => ({ id, title: `Task ${id}`, worked_ms: 600_000, landed_at: new Date().toISOString(), ...over });

let pinia: ReturnType<typeof stores>;
let bricks: WallBrick[];
beforeEach(() => {
  // Without a layout the page would have no width.
  Object.defineProperties(HTMLElement.prototype, { clientWidth: { configurable: true, value: 1000 }, clientHeight: { configurable: true, value: 320 } });
  pinia = stores();
  useConfigStore().server = settingsWith();
  bricks = [aBrick('1'), aBrick('2')];
});
afterEach(() => {
  for (const size of ['clientWidth', 'clientHeight']) Reflect.deleteProperty(HTMLElement.prototype, size);
  vi.unstubAllGlobals();
});

const serveWall = (wall: () => object | Refusal = () => ({ landed_lately: bricks.length, bricks })) => serveChats([aChat('a')], { 'GET /tasks/wall': () => wall() as never });
const wall = () => document.querySelector<HTMLElement>('section[aria-label="The wall"]');
const onWall = () => wall()!.querySelectorAll('.wall__brick').length;
const links = () => [...wall()!.querySelectorAll('a')].map((a) => a.getAttribute('aria-label'));
const needs = () => [...document.querySelectorAll('section[aria-labelledby="needs-you"] a')].map((a) => a.textContent!.replace(/\s+/g, ' ').trim());

describe('the wall above a new chat', () => {
  it('has a brick for each task that has landed, which opens it', async () => {
    serveWall();
    const { router } = await show(ChatPage, { pinia, at: '/chat' });
    expect(wall()!.querySelector('svg')!.getAttribute('aria-label')).toBe('2 tasks landed in the last seven days');
    expect(wall()!.textContent).toContain('2 tasks landed in 7 days');
    const last = [...wall()!.querySelectorAll('rect')].at(-1)!;
    last.dispatchEvent(new PointerEvent('pointerenter'));
    await settle();
    expect(wall()!.textContent).toContain('Task 2');
    last.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/board?task=2');
  });

  it('gets one more when a task lands', async () => {
    serveWall();
    const tasks = useTaskStore();
    tasks.tasks = [aTask({ id: '3', title: 'New colors', status: 'committing' })];
    await show(ChatPage, { pinia, at: '/chat' });
    expect(onWall()).toBe(2);
    bricks = [...bricks, aBrick('3')];
    tasks.tasks = [aTask({ id: '3', title: 'New colors', status: 'done' })];
    await settle();
    expect(onWall()).toBe(3);
    expect(links()).toEqual([]);
  });

  it('tells apart what is at work, waits and has failed', async () => {
    serveWall();
    useTaskStore().tasks = [
      aTask({ id: 'w', title: 'Export', status: 'waiting' }), aTask({ id: 'r', title: 'Sign out', status: 'in_progress' }),
      aTask({ id: 'f', title: 'Hours', status: 'failed', failure_category: 'agent_error' }), aTask({ id: 'b', title: 'Later', status: 'backlog' }),
      aTask({ id: 'q', title: 'Asks another task', status: 'waiting', asked: [{ kind: 'task', id: 'r' }] as never }),
    ];
    await show(ChatPage, { pinia, at: '/chat' });
    expect(links().sort()).toEqual(['Export, waits for you', 'Hours, failed', 'Sign out, at work']);
    expect(needs()).toHaveLength(2);
    expect(needs().join()).toMatch(/Export\s*Ready to review/);
  });

  it('is there when nothing has landed, without a number', async () => {
    serveWall(() => ({ landed_lately: 0, bricks: [] }));
    await show(ChatPage, { pinia, at: '/chat' });
    expect(wall()!.querySelectorAll('.wall__brick')).toHaveLength(0);
    expect(wall()!.textContent).toBe('Every task that lands becomes a brick.');
    expect(needs()).toEqual([]);
  });

  it('says when it could not be loaded, and the chat works without it', async () => {
    serveWall(() => new Refusal(500, 'The server had a fault.'));
    await show(ChatPage, { pinia, at: '/chat' });
    expect(alerts()).toEqual(['What has landed could not be loaded. The server had a fault.']);
  });

  it('goes with the first message, and is not in a chat in which something was said', async () => {
    const server = serveWall();
    server.state.messages.a = [message('user', 'Hello')];
    await show(ChatPage, { pinia, at: '/chat' });
    expect(wall()).toBeNull();
    await press('New chat');
    expect(wall()).not.toBeNull();
  });
});
