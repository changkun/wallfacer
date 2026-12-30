// When what waits for the person is asked for, without the page that lists it.
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { Inbox } from '../api/types.gen';
import { useProductionNews } from '../production/news';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { anItem, inboxOf } from '../../tests/inbox';
import { minutesAgo } from '../../tests/shipping';
import { openWorkspace, Refusal, serve, settle, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import { useInboxStore } from './inbox';

/** What the server answers, which a test changes. */
let says: Inbox | Refusal;
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'setInterval', 'clearInterval', 'Date'], shouldAdvanceTime: true });
  says = inboxOf(anItem('a'), anItem('b', { workspace: 'two' }));
});
afterEach(() => { vi.useRealTimers(); });

async function start() {
  stores();
  openWorkspace();
  useTaskStore().replace([aTask({ id: 'a', status: 'waiting' }), aTask({ id: 'c', status: 'in_progress' })]);
  const server = serve({ 'GET /api/inbox': () => says, 'GET /shipping': { repositories: [], coming: [], others: [], others_total: 0 } });
  const store = useInboxStore();
  await pass(2000);
  const before = server.sent('GET /api/inbox').length;
  return { store, asked: () => server.sent('GET /api/inbox').length - before };
}
async function pass(ms: number) {
  await vi.advanceTimersByTimeAsync(ms);
  await settle();
}

test('counts what waits in all workspaces', async () => {
  const { store } = await start();
  expect(store.count).toBe(2);
});

test('is asked again when a task changes, once for all that changes in the same second', async () => {
  const { store, asked } = await start();
  says = inboxOf();
  const tasks = useTaskStore();
  tasks.put(aTask({ id: 'a', status: 'committing' }));
  await pass(10);
  expect([asked(), store.count]).toEqual([1, 0]);
  for (const status of ['waiting', 'done', 'failed'] as const) {
    tasks.put(aTask({ id: 'a', status }));
    await pass(100);
  }
  expect(asked()).toBe(1);
  await pass(1000);
  expect(asked()).toBe(2);
});

test('is not asked again for the steps of a task at work, but for a remark about it', async () => {
  const { asked } = await start();
  const tasks = useTaskStore();
  tasks.put(aTask({ id: 'c', status: 'in_progress', turns: 3, updated_at: minutesAgo(-1) }));
  await pass(1500);
  expect(asked()).toBe(0);
  tasks.put(aTask({ id: 'c', status: 'in_progress', remarks: [{ id: 'r1', person: 'ada', name: 'Ada', text: 'Also on Sundays?', sent: minutesAgo(1), unread: true }] }));
  await pass(1500);
  expect(asked()).toBe(1);
});

test.each([
  ['production', () => useProductionNews().tell()],
  ['another workspace', () => { useWorkspacesStore().counts = [{ workspace: 'two', in_progress: 0, waiting: 1 }]; }],
])('is asked again when something changes in %s', async (_, change) => {
  const { asked } = await start();
  change();
  await pass(1500);
  expect(asked()).toBe(1);
});

test('is asked each minute, without a page that shows it', async () => {
  const { asked } = await start();
  await pass(3 * 60_000);
  expect(asked()).toBe(3);
});

test('an answer that fails leaves the last one', async () => {
  const { store } = await start();
  says = new Refusal(500, 'The disk is full.');
  await store.reload();
  expect([store.count, store.inbox.error.value]).toEqual([2, 'The disk is full.']);
});
