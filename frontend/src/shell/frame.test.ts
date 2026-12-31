// What the frame of the console keeps in step with the rest: the live tasks,
// the address and the title of the browser's tab.
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { h, ref, watch } from 'vue';
import { useRouter } from 'vue-router';
import type { Task, Workspace, WorkspaceList, WorkspaceState } from '../api/types';
import { useFileTreeStore } from '../files/fileTree';
import { useInboxStore } from '../inbox/inbox';
import { useConnection } from '../lib/connection';
import { usePreviews } from '../preview/previews';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useWorkspacesStore } from '../stores/workspaces';
import { enlarged } from '../ui/diagram/enlarged';
import { useToastStore } from '../ui/toast';
import { aDrawing } from '../../tests/diagrams';
import { anItem, inboxOf } from '../../tests/inbox';
import { aWorkspace, FakeSocket, FakeStream, key, later, openWorkspace, press, pull, Refusal, serve, settle, show, stores, windowIs, wordsOf, type Answers } from '../../tests/page';
import AppLayout from './AppLayout.vue';
import { useAccount } from './useAccount';
import { useLiveTasks } from './useLiveTasks';
import { usePageTitle } from './usePageTitle';
import { useWorkspaceAddress } from './useWorkspaceAddress';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  serve({});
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

describe('a sign-in that failed', () => {
  it.each([['access_denied', 'Sign-in was denied.'], ['invalid_id_token', 'Sign-in failed. Try again.']])('says so, and leaves the address: %s', async (why, said) => {
    const { got } = await use(() => { useAccount(); return useRouter(); }, `/board?task=a&auth_error=${why}`);
    await settle();
    expect(useToastStore().toasts.map((one) => [one.kind, one.message])).toEqual([['error', said]]);
    expect(got.currentRoute.value.fullPath).toBe('/board?task=a');
  });
});

describe('the width of the sidebar', () => {
  const edge = () => document.querySelector('[aria-label="Sidebar width"]');
  const width = () => document.querySelector<HTMLElement>('.app-shell')!.style.getPropertyValue('--rail-w');
  const kept = () => localStorage.getItem('wallfacer-sidebar-width');

  it('is what the person pulls it to within its limits, and the usual one after a double click', async () => {
    await show(AppLayout, { pinia });
    expect([width(), kept()]).toEqual(['220px', null]);
    await pull(edge()!, 40);
    expect([width(), kept()]).toEqual(['260px', '260']);
    await pull(edge()!, 900);
    expect(width()).toBe('360px');
    await pull(edge()!, -900);
    expect(width()).toBe('200px');
    await key(edge()!, 'ArrowRight');
    expect([width(), kept()]).toEqual(['220px', '220']);
    edge()!.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await settle();
    expect([width(), kept()]).toEqual(['220px', null]);
  });

  it('follows the pointer at once, and is there again after the sidebar was folded', async () => {
    localStorage.setItem('wallfacer-sidebar-width', '300');
    await show(AppLayout, { pinia });
    const rail = document.querySelector('.app-rail')!;
    await pull(edge()!, -20, { hold: true });
    expect([width(), rail.classList.contains('app-rail--pulled')]).toEqual(['280px', true]);
    edge()!.dispatchEvent(new PointerEvent('pointerup', { bubbles: true }));
    await settle();
    expect(rail.classList.contains('app-rail--pulled')).toBe(false);
    await press('Collapse navigation');
    expect([edge(), rail.classList.contains('app-rail--fold')]).toEqual([null, true]);
    await press('Expand navigation');
    expect([edge() !== null, width()]).toEqual([true, '280px']);
  });

  it('is not chosen on a phone, which has no sidebar', async () => {
    windowIs(390);
    await show(AppLayout, { pinia });
    expect(edge()).toBeNull();
  });
});

describe('the live tasks', () => {
  it('follow the stream', async () => {
    await use(useLiveTasks);
    const stream = FakeStream.of('/tasks/stream');
    stream.send('snapshot', [task]);
    stream.send('task-updated', { ...task, title: 'B' });
    expect(useTaskStore().tasks.map((t) => t.title)).toEqual(['B']);
    stream.send('task-deleted', { id: 'a' });
    expect(useTaskStore().tasks).toEqual([]);
  });

  it('are those of the workspace that the tab goes to', async () => {
    await use(useLiveTasks);
    FakeStream.of('/tasks/stream').send('snapshot', [task]);
    openWorkspace('two', ['/srv/site']);
    expect(useTaskStore().tasks).toEqual([]);
    expect(FakeStream.held().map((s) => s.address)).toEqual(['/api/o/local/w/two/tasks/stream']);
    FakeStream.held()[0].send('snapshot', [{ ...task, title: 'C' }]);
    expect(useTaskStore().tasks.map((t) => t.title)).toEqual(['C']);
  });

  it('come with what goes on in the other workspaces', async () => {
    await use(useLiveTasks);
    const counts = [{ workspace: 'two', in_progress: 1, waiting: 0 }];
    FakeStream.of('/tasks/stream').send('counts', counts);
    expect(useWorkspacesStore().counts).toEqual(counts);
  });

  it('come with their previews, which are forgotten with the workspace', async () => {
    await use(useLiveTasks);
    const previews = [{ of: 'folder', started_at: '2026-12-25T10:00:00Z', programs: [] }];
    FakeStream.of('/tasks/stream').send('previews', previews);
    expect(usePreviews().all).toEqual(previews);
    openWorkspace('two', ['/srv/site']);
    expect(usePreviews().all).toEqual([]);
  });

  const deleted = { 'GET /tasks/stream': new Refusal(404, 'There is no such workspace.', 'workspace_not_found') };
  const toasts = () => useToastStore().toasts.map((t) => t.message);

  it('end with the workspace when somebody deletes it, and the next one takes its place', async () => {
    const [, two] = useWorkspacesStore().workspaces;
    serve({
      ...deleted, 'GET /api/workspaces': { workspaces: [two] },
      'POST /api/workspaces/two/open': aWorkspace('two', two.folders), 'GET /tasks': [],
    });
    await use(useLiveTasks);
    await settle();
    expect(useWorkspacesStore().activeId).toBe('two');
    expect(toasts()).toEqual(['Workspace app was deleted.']);
  });

  it('leave the tab without a workspace when there is no other', async () => {
    serve({ ...deleted, 'GET /api/workspaces': { workspaces: [] } });
    await use(useLiveTasks);
    await settle();
    expect(useWorkspacesStore().activeId).toBe('');
  });

  it('stay when only the stream was refused', async () => {
    serve({ ...deleted, 'GET /api/workspaces': { workspaces: useWorkspacesStore().workspaces } });
    await use(useLiveTasks);
    await settle();
    expect(useWorkspacesStore().activeId).toBe('one');
    expect(toasts()).toEqual([]);
  });

  it('tell whether the server answers, also while no workspace is open', async () => {
    openWorkspace('');
    await use(useLiveTasks);
    expect(FakeStream.held()).toEqual([]);
    expect(useConnection().state).toBe('ok');
  });

  it('are out of date only once the server has been away for a moment', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout', 'Date'] });
    try {
      void show({ setup() { useLiveTasks(); return () => null; } }, { pinia });
      await vi.advanceTimersByTimeAsync(20);
      const connection = useConnection();
      FakeSocket.there = false;
      FakeSocket.held()[0].close();
      await vi.advanceTimersByTimeAsync(400);
      expect(connection.offline).toBe(false);
      await vi.advanceTimersByTimeAsync(700);
      expect(connection.offline).toBe(true);
      FakeSocket.there = true;
      await vi.advanceTimersByTimeAsync(8000);
      expect(connection.offline).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it('come with the settings of the server that was started again', async () => {
    const server = serve({ 'GET /api/config': { version: 'new' } });
    await use(useLiveTasks);
    expect(server.calls).toEqual([]);
    useConnection().now('reconnecting');
    useConnection().now('ok');
    await settle();
    expect(useConfigStore().server?.version).toBe('new');
  });

  it('come with the workspace itself, which a slower answer to a request does not take back', async () => {
    const limit = () => useOpenWorkspaceStore().state?.parallel_limit;
    const asOf = (parallel_limit: number, id = 'one') => aWorkspace(id, ['/srv/app'], { parallel_limit });
    const { answer, give } = later<WorkspaceState>();
    serve({ 'GET /': () => answer });
    await use(useLiveTasks);
    const stream = FakeStream.of('/tasks/stream');
    stream.send('workspace', asOf(7));
    expect(limit()).toBe(7);

    const loading = useOpenWorkspaceStore().load();
    stream.send('workspace', asOf(9));
    give(asOf(8));
    await loading;
    expect(limit()).toBe(9);
    stream.send('workspace', asOf(3, 'two'));
    expect(limit()).toBe(9);
  });
});

describe('the address', () => {
  const list = () => ({ 'GET /api/workspaces': { workspaces: useWorkspacesStore().workspaces, folder_window: true } });
  const opens = {
    'POST /api/workspaces/{id}/open': (_: unknown, url: URL) => { const id = url.pathname.split('/').at(-2)!; return aWorkspace(id, [`/srv/${id}`]); },
    'GET /tasks': [],
  };
  const start = async <Call extends string>(at: string, answers: Answers<Call>) => {
    openWorkspace('');
    const server = serve({ ...list() }, answers);
    const page = await use(useWorkspaceAddress, at);
    expect(page.got.value).toBe(false);
    await useWorkspacesStore().list();
    await settle();
    return { ...page, opened: server.calls.map((c) => c.call).filter((c) => c.startsWith('POST')) };
  };
  const toasts = () => useToastStore().toasts.map((t) => t.message);

  it('names the workspace, and keeps the rest of itself', async () => {
    const { router } = await use(useWorkspaceAddress, '/docs/guide?q=a#limits');
    openWorkspace('two');
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/docs/guide?q=a&ws=two#limits');
    await router.push('/plan#top');
    expect(router.currentRoute.value.fullPath).toBe('/plan?ws=two#top');
  });

  it('keeps the workspace whose settings a link opens, until the person goes to another one', async () => {
    const { router } = await start('/settings?tab=hooks&of=two', opens);
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=hooks&of=two&ws=one');
    openWorkspace('three');
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=hooks&ws=three');
  });

  it('opens the workspace of a link', async () => {
    const { got, router, opened } = await start('/board?task=a&ws=two', opens);
    expect(opened).toEqual(['POST /api/workspaces/two/open']);
    expect(router.currentRoute.value.fullPath).toBe('/board?task=a&ws=two');
    expect(got.value).toBe(true);
  });

  it('opens the one that was opened last when it names none, and leaves out those without a folder', async () => {
    useWorkspacesStore().workspaces.unshift({ id: 'old', name: 'old', folders: [] as string[] } as Workspace);
    const { router } = await start('/board', opens);
    expect(useWorkspacesStore().activeId).toBe('one');
    expect(router.currentRoute.value.fullPath).toBe('/board?ws=one');
  });

  it('keeps what a link names, although a page empties itself for another workspace', async () => {
    openWorkspace('');
    serve({ ...list(), ...opens });
    const page = { setup() {
      const router = useRouter();
      watch(() => useOpenWorkspaceStore().foldersKey, () => { void router.push('/plan'); });
      return () => null;
    } };
    const { router } = await show({ setup() {
      const ready = useWorkspaceAddress();
      return () => (ready.value ? h(page) : null);
    } }, { pinia, at: '/plan?spec=specs/a.md&ws=two' });
    await useWorkspacesStore().list();
    await settle();
    expect(router.currentRoute.value.query).toEqual({ spec: 'specs/a.md', ws: 'two' });
  });

  it('says when a link names a workspace that is not here, and opens the last one', async () => {
    await start('/board?ws=gone', opens);
    expect(toasts()).toEqual(['The workspace in this link was not found.']);
    expect(useWorkspacesStore().activeId).toBe('one');
  });

  it('says when the workspace cannot be opened, and leaves the choice to the person', async () => {
    const { got } = await start('/board?ws=two', { ...opens, 'POST /api/workspaces/two/open': new Refusal(500, 'The disk is gone.') });
    expect(toasts()).toEqual(['The workspace in this link was not opened. The disk is gone.']);
    expect([useWorkspacesStore().activeId, got.value]).toEqual(['one', true]);
  });

  it('waits for the list, and shows a page when it cannot be had', async () => {
    let up = false;
    openWorkspace('');
    serve({ ...opens, 'GET /api/workspaces': () => (up ? { workspaces: [aWorkspace('one', ['/srv/app']).workspace] } : new Refusal(500, 'broken')) });
    const { got } = await use(useWorkspaceAddress, '/board');
    await useWorkspacesStore().list();
    expect(got.value).toBe(true);
    up = true;
    await useWorkspacesStore().list();
    await settle();
    expect(useWorkspacesStore().activeId).toBe('one');
  });
});

it('the title counts what waits for the person, and names the page and the workspace', async () => {
  openWorkspace();
  const server = serve({ 'GET /api/inbox': inboxOf() });
  await use(() => usePageTitle(ref(false)), '/schedule');
  expect(document.title).toBe('Schedule · app · Wallfacer');
  server.answers({ 'GET /api/inbox': inboxOf(anItem('b'), anItem('c')) });
  await useInboxStore().reload();
  await settle();
  expect(document.title).toBe('(2) Schedule · app · Wallfacer');
});

it('the page is busy from the start until its first workspace is open', async () => {
  const [listed, opened] = [later<Partial<WorkspaceList>>(), later<WorkspaceState>()];
  serve({
    'GET /api/workspaces': () => listed.answer,
    'POST /api/workspaces/one/open': () => opened.answer, 'GET /tasks': [],
  });
  openWorkspace('');
  await show(AppLayout, { pinia });
  const busy = () => document.querySelector('.app-main')!.getAttribute('aria-busy');
  expect(busy()).toBe('true');
  listed.give({ workspaces: [aWorkspace('one', ['/srv/app']).workspace] });
  await settle();
  expect(busy()).toBe('true');
  opened.give(aWorkspace('one', ['/srv/app']));
  await settle();
  expect(busy()).toBeNull();
});

it('an enlarged diagram is over the page, until the page is left', async () => {
  serve({ 'GET /tasks': [] });
  const { router } = await show(AppLayout, { pinia });
  enlarged.value = { drawn: aDrawing, pictures: 'own' };
  await settle();
  expect(document.querySelector('[role="dialog"] iframe[title="Diagram"]')).not.toBeNull();
  await router.push('/plan');
  await settle();
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

it('the key of the files leads to them, and into their list', async () => {
  serve({ 'GET /tasks': [], 'GET /explorer/tree': [], 'GET /git/status': [] });
  openWorkspace('one', ['/srv/app']);
  const { router } = await show(AppLayout, { pinia, at: '/board' });
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'e', bubbles: true }));
  await settle();
  expect(router.currentRoute.value.path).toBe('/files');
  expect(useFileTreeStore().wanted).toBe(true);
});

it('the key of a new task leads to the board, and leaves a task open that is there', async () => {
  serve({ 'GET /tasks': [] });
  const { router } = await show(AppLayout, { pinia, at: '/shipping' });
  const press = async () => { document.dispatchEvent(new KeyboardEvent('keydown', { key: 'n', bubbles: true })); await settle(); };
  await press();
  expect(router.currentRoute.value.path).toBe('/board');
  await router.push('/board?task=t1');
  await press();
  expect(router.currentRoute.value.query.task).toBe('t1');
});

it('the key of a new chat leads to an empty one in no project', async () => {
  serve({ 'GET /tasks': [] });
  const { router } = await show(AppLayout, { pinia, at: '/shipping' });
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'O', shiftKey: true, ctrlKey: true, bubbles: true }));
  await settle();
  expect(router.currentRoute.value.fullPath).toBe('/chat?chat=new&ws=one');
});

it('the key of Plan leads there, and from there to the board', async () => {
  serve({ 'GET /tasks': [] });
  const { router } = await show(AppLayout, { pinia, at: '/shipping' });
  const press = async () => { document.dispatchEvent(new KeyboardEvent('keydown', { key: 'p', bubbles: true })); await settle(); };
  await press();
  expect(router.currentRoute.value.path).toBe('/plan');
  await press();
  expect(router.currentRoute.value.path).toBe('/board');
});

it('the page is busy and covered while another workspace is opened', async () => {
  const opened = later<WorkspaceState>();
  serve({ 'POST /api/workspaces/two/open': () => opened.answer, 'GET /tasks': [] });
  await show(AppLayout, { pinia });
  const main = () => document.querySelector('.app-main')!;
  expect(main().getAttribute('aria-busy')).toBeNull();
  const switching = useWorkspacesStore().activate('two');
  await settle();
  expect(main().getAttribute('aria-busy')).toBe('true');
  expect(wordsOf(main())).toContain('Opening the workspace…');
  opened.give(aWorkspace('two', ['/srv/site']));
  await switching;
  await settle();
  expect(main().getAttribute('aria-busy')).toBeNull();
});
