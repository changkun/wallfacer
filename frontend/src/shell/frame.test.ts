// What the frame of the console keeps in step with the rest: the live tasks,
// the address and the title of the browser's tab.
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createHead } from '@unhead/vue/client';
import { h, watch } from 'vue';
import { useRouter } from 'vue-router';
import type { ServerConfig, Task, Workspace } from '../api/types';
import { useConnection } from '../lib/connection';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { useToastStore } from '../ui/toast';
import { FakeEventSource, serve, settle, show, stores } from '../../tests/page';
import { useLiveTasks } from './useLiveTasks';
import { usePageTitle } from './usePageTitle';
import { useWorkspaceAddress } from './useWorkspaceAddress';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useWorkspacesStore().workspaces = [
    { id: 'one', name: 'app', folders: ['/srv/app'] }, { id: 'two', name: 'site', folders: ['/srv/site'] },
  ] as Workspace[];
});
/** Runs a composable inside a component, and gives back what it returns. */
async function use<T>(composable: () => T, at?: string) {
  let got!: T;
  const page = await show({ setup() { got = composable(); return () => null; } }, { pinia, at });
  return { got, ...page };
}
const task = { id: 'a', status: 'in_progress', title: 'A' } as Task;

describe('the live tasks', () => {
  it('follow the stream', async () => {
    await use(useLiveTasks);
    const stream = FakeEventSource.of('/api/tasks/stream');
    stream.send('snapshot', [task]);
    stream.send('task-updated', { ...task, title: 'B' });
    expect(useTaskStore().tasks.map((t) => t.title)).toEqual(['B']);
    stream.send('task-deleted', { id: 'a' });
    expect(useTaskStore().tasks).toEqual([]);
  });

  it('give way to those of a workspace that another tab has opened', async () => {
    const server = serve({ 'GET /api/config': { workspace_id: 'two', workspaces: ['/srv/site'] } });
    useConfigStore().server = { workspace_id: 'one', workspaces: ['/srv/app'] } as ServerConfig;
    await use(useLiveTasks);
    const stream = FakeEventSource.of('/api/tasks/stream');
    stream.send('snapshot', [task]);
    stream.send('workspace', { id: 'one' });
    expect(useTaskStore().tasks).toHaveLength(1);
    stream.send('workspace', { id: 'two' });
    expect(useTaskStore().tasks).toEqual([]);
    await settle();
    expect(useConfigStore().workspaceId).toBe('two');
    expect(server.calls.map((c) => c.call)).toEqual(['GET /api/config']);
  });

  it('come with what goes on in the other workspaces', async () => {
    useConfigStore().server = { workspace_id: 'one', workspaces: ['/srv/app'] } as ServerConfig;
    await use(useLiveTasks);
    const groups = [{ key: 'k2', in_progress: 1, waiting: 0 }];
    FakeEventSource.of('/api/tasks/stream').send('active_groups', groups);
    expect(useConfigStore().server?.active_groups).toEqual(groups);
  });

  it('are out of date only once the stream has been away for a moment', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      void show({ setup() { useLiveTasks(); return () => null; } }, { pinia });
      await vi.advanceTimersByTimeAsync(20);
      const connection = useConnection();
      const stream = FakeEventSource.of('/api/tasks/stream');
      stream.onopen?.();
      stream.onerror?.();
      await vi.advanceTimersByTimeAsync(400);
      expect(connection.offline).toBe(false);
      await vi.advanceTimersByTimeAsync(700);
      expect(connection.offline).toBe(true);
      FakeEventSource.of('/api/tasks/stream').onopen?.();
      await vi.advanceTimersByTimeAsync(1);
      expect(connection.offline).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it('come back within seconds of the server, however long it was away', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      void show({ setup() { useLiveTasks(); return () => null; } }, { pinia });
      await vi.advanceTimersByTimeAsync(20);
      let waited = 0;
      for (let tries = 1; tries <= 10; tries++) {
        const from = Date.now();
        FakeEventSource.of('/api/tasks/stream').onerror?.();
        while (FakeEventSource.all.length === tries) await vi.advanceTimersByTimeAsync(100);
        waited = Math.max(waited, Date.now() - from);
      }
      expect(waited).toBeLessThan(8000);
    } finally {
      vi.useRealTimers();
    }
  });

  it('come with the settings of the server that was started again', async () => {
    const server = serve({ 'GET /api/config': { workspace_id: 'one', workspaces: ['/srv/app'] } });
    await use(useLiveTasks);
    FakeEventSource.of('/api/tasks/stream').onopen?.();
    await settle();
    expect(server.calls).toEqual([]);
    useConnection().now('reconnecting');
    useConnection().now('ok');
    await settle();
    expect(server.calls.map((c) => c.call)).toEqual(['GET /api/config']);
  });
});

describe('the address', () => {
  const config = (id: string) => ({ workspace_id: id, workspaces: [`/srv/${id}`] }) as ServerConfig;

  it('names the workspace, and keeps the rest of itself', async () => {
    const { router } = await use(useWorkspaceAddress, '/docs/guide?q=a#limits');
    useConfigStore().server = config('one');
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/docs/guide?q=a&ws=one#limits');
    await router.push('/plan#top');
    expect(router.currentRoute.value.fullPath).toBe('/plan?ws=one#top');
  });

  it('opens the workspace of a link', async () => {
    const server = serve({ 'POST /api/workspaces/two/activate': config('two'), 'GET /api/tasks': [] });
    const { got, router } = await use(useWorkspaceAddress, '/board?task=a&ws=two');
    useConfigStore().server = config('one');
    await settle();
    await got.openAsked();
    await settle();
    expect(server.calls[0].call).toBe('POST /api/workspaces/two/activate');
    expect(router.currentRoute.value.fullPath).toBe('/board?task=a&ws=two');
  });

  it('keeps what a link names, although a page empties itself for another workspace', async () => {
    serve({ 'POST /api/workspaces/two/activate': config('two'), 'GET /api/tasks': [] });
    const page = { setup() {
      const router = useRouter();
      watch(() => useConfigStore().foldersKey, (_now, before) => { if (before) void router.push('/plan'); });
      return () => null;
    } };
    let got!: ReturnType<typeof useWorkspaceAddress>;
    const { router } = await show({ setup() {
      got = useWorkspaceAddress();
      return () => (got.opening.value ? null : h(page));
    } }, { pinia, at: '/plan?spec=specs/a.md&ws=two' });
    useConfigStore().server = config('one');
    await settle();
    await got.openAsked();
    await settle();
    expect(router.currentRoute.value.query).toEqual({ spec: 'specs/a.md', ws: 'two' });
    expect(got.opening.value).toBe(false);
  });

  it('says when a link names a workspace that is not here', async () => {
    useConfigStore().server = config('one');
    const { got } = await use(useWorkspaceAddress, '/board?ws=gone');
    await got.openAsked();
    expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The workspace of this link does not exist here.']);
  });
});

it('the title counts the running tasks and names the page and the workspace', async () => {
  const head = createHead();
  useConfigStore().server = { workspace_id: 'one' } as ServerConfig;
  const titled = {
    setup() { usePageTitle(); return () => null; },
  };
  const { createApp } = await import('vue');
  const { createMemoryHistory, createRouter } = await import('vue-router');
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/:rest(.*)*', component: titled }] });
  await router.push('/routines');
  const app = createApp(titled).use(pinia).use(router).use(head);
  app.mount(document.createElement('div'));
  await settle();
  expect(document.title).toBe('Routines · app · Wallfacer');
  useTaskStore().replace([task, { ...task, id: 'b' }]);
  await settle();
  expect(document.title).toBe('(2) Routines · app · Wallfacer');
  app.unmount();
});
