import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick, ref } from 'vue';
import { RouterView } from 'vue-router';
import type { Task } from '../api/types';
import type { AgentAtWork } from '../api/types.gen';
import BoardPage from '../board/BoardPage.vue';
import { useChatStore } from '../chat/chats';
import { useWaitingErrors } from '../production/waiting';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { settingsWith } from '../../tests/models';
import { control, FakeStream, openWorkspace, serve, settle, show, stores, textsIn, windowIs } from '../../tests/page';
import { aPage, aRepository, commit, minutesAgo } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import AppRail from './AppRail.vue';
import BottomBar from './BottomBar.vue';
import { useAgentsStore } from './agents';
import { SHELF_PAGES, WAY_PAGES } from './nav';
import { useLiveTasks } from './useLiveTasks';
import { usePageTitle } from './usePageTitle';

const task = (id: string, status: string) => ({ id, status, title: id, updated_at: '', created_at: '' }) as Task;

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  serve({ 'GET /git/status': [] });
});
const rail = (props: { collapsed: boolean }, at = '/board') =>
  show(AppRail, { pinia, props, at });

describe('the rail', () => {
  it('has the search first, then the pages in the order of the work, then what is at hand', async () => {
    const { host } = await rail({ collapsed: false });
    const groups = [...host.querySelectorAll('.rail-group')].map((g) => [...g.querySelectorAll('.nav-label')].map((l) => l.textContent));
    expect(groups).toEqual([
      ['Search'], ['Chat', 'Plan', 'Board', 'Shipping'], ['Schedule', 'Notes', 'Files', 'Whiteboard', 'Agents'],
    ]);
  });

  it('links its pages and marks the one on screen', async () => {
    const { host } = await rail({ collapsed: false }, '/plan?spec=a.md');
    for (const page of [...WAY_PAGES, ...SHELF_PAGES]) {
      expect(host.querySelector(`[data-nav="${page.id}"]`)?.getAttribute('href')).toBe(page.to);
    }
    const current = [...host.querySelectorAll('[aria-current="page"]')].map((a) => a.getAttribute('data-nav'));
    expect(current).toEqual(['plan']);
  });

  it('names the pages in a tooltip once it is folded', async () => {
    const { host } = await rail({ collapsed: true });
    expect(host.querySelector('[data-nav="plan"]')!.getAttribute('title')).toBe('Plan');
  });

  it('has at the board how many tasks wait for the person, as the bar of a phone and the title of the tab', async () => {
    useTaskStore().replace([
      aTask({ id: 'a', status: 'in_progress' }), aTask({ id: 'b', status: 'waiting' }), aTask({ id: 'c', status: 'failed' }), aTask({ id: 'd' }),
      aTask({ id: 'asks', status: 'waiting', asked: [{ kind: 'task', id: 'a' }] as never }), aTask({ id: 'plan', status: 'failed', kind: 'routine' }),
    ]);
    windowIs(390);
    const Frame = { components: { AppRail, BottomBar }, setup: () => usePageTitle(ref(false)), template: '<AppRail :collapsed="true" /><BottomBar />' };
    await show(Frame, { pinia, at: '/plan' });
    const board = [...document.querySelectorAll('a[href="/board"]')];
    expect(board.map((a) => [a.getAttribute('aria-label'), a.querySelector('.page-sign')!.textContent])).toEqual([['Board, 1 waiting, 1 failed', '2'], ['Board, 1 waiting, 1 failed', '2']]);
    expect(document.title).toMatch(/^\(2\) Plan/);
  });

  it('says what an agent does only when it is more than that it runs, which is the name of the list', async () => {
    useConfigStore().server = settingsWith();
    useTaskStore().replace([aTask({ id: 'a', title: 'Greet', status: 'in_progress' }), aTask({ id: 'b', title: 'Wave', status: 'in_progress' }), aTask({ id: 'c', title: 'Sing', status: 'committing' })]);
    await rail({ collapsed: false }, '/plan');
    expect(textsIn(document.querySelector('[role="group"][aria-label="Running"]')!)).toBe('Running Greet Wave Sing Merging');
  });

  it('counts what waits for the person at Board and Shipping, and not what runs', async () => {
    serve({ 'GET /git/status': [], 'GET /shipping': aPage({ repositories: [aRepository({ failure: { commit: commit(3), subject: 'one lock', since: minutesAgo(9), tasks: [], others: true, repair: null } })] }) });
    const tasks = useTaskStore();
    const { host } = await rail({ collapsed: false }, '/plan');
    const at = (page: string) => { const entry = host.querySelector(`[data-nav="${page}"]`)!; return [entry.querySelector('.page-sign')?.textContent, entry.getAttribute('aria-label')]; };
    expect(at('board')).toEqual([undefined, null]);
    expect(at('shipping')).toEqual(['1', 'Shipping, 1 waiting']);
    tasks.replace([task('a', 'in_progress'), task('b', 'waiting'), task('c', 'failed'), task('d', 'backlog')]);
    useWaitingErrors().count = 2;
    await nextTick();
    expect(at('board')).toEqual(['2', 'Board, 1 waiting, 1 failed']);
    expect(at('shipping')).toEqual(['3', 'Shipping, 3 waiting']);
  });

  it('names what runs with the word of the board, and not while the board is open', async () => {
    serve({ 'GET /git/status': [] });
    openWorkspace();
    useTaskStore().replace([aTask({ id: 'a', title: 'Greet', status: 'in_progress', steps: [{ name: 'Implementation' } as never] })]);
    const work = () => [...document.querySelectorAll<HTMLElement>('.running__row')].map((a) => a.title);
    const Shell = { components: { AppRail, RouterView }, template: '<AppRail :collapsed="false" /><RouterView />' };
    const { router } = await show(Shell, { pinia, at: '/plan', routes: [{ path: '/board', component: BoardPage }, { path: '/:rest(.*)*', component: { template: '<div />' } }] });
    expect(work()).toEqual(['Greet\nImplementation']);
    await router.push('/board');
    await settle();
    expect(document.querySelector('[data-task="a"]')!.textContent).toContain('Implementation');
    expect(work()).toEqual([]);
    await router.push('/plan');
    await settle();
    expect(work()).toHaveLength(1);
  });

  it('says that something runs only while it does, whoever is signed in', async () => {
    useAuthStore().me = { sub: 'u1', name: 'Ada', email: 'ada@example.com', roles: [], orgs: [] } as never;
    await rail({ collapsed: false }, '/plan');
    const running = () => document.querySelector('[role="group"][aria-label="Running"]');
    expect(running()).toBeNull();
    useTaskStore().replace([aTask({ id: 'a', title: 'Greet', status: 'in_progress' })]);
    await nextTick();
    expect(textsIn(running()!)).toBe('Running Greet');
  });

  it('opens the task of an agent at work, also when it is folded', async () => {
    useConfigStore().server = settingsWith();
    useTaskStore().replace([task('a', 'in_progress'), task('b', 'waiting')]);
    const { host, router } = await rail({ collapsed: true }, '/plan');
    const work = [...host.querySelectorAll<HTMLElement>('.running__row')];
    expect(work.map((a) => a.title)).toEqual(['a\nClaude']);
    work[0].click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/board?task=a');
  });

  it('lists what else an agent works at, and opens its page', async () => {
    serve({ 'GET /git/status': [], 'GET /tasks/behind': { behind: {} } });
    openWorkspace();
    const Shell = { components: { AppRail }, setup() { useLiveTasks(); }, template: '<AppRail :collapsed="false" />' };
    const { router } = await show(Shell, { pinia, at: '/plan' });
    const tell = async (agents: AgentAtWork[]) => { FakeStream.of('/tasks/stream').send('agents', agents); await settle(); };
    await tell([{ kind: 'note', id: 'n1', name: 'Monday', activity: 'note', started_at: minutesAgo(1) }]);
    expect(textsIn(document.querySelector('[role="group"][aria-label="Running"]')!)).toBe('Running Monday Writing');
    control(/^Monday\. Writing/).click();
    await settle();
    expect(router.currentRoute.value.path).toBe('/notes/n1');
    await tell([]);
    expect(document.querySelector('[role="group"][aria-label="Running"]')).toBeNull();
  });

  it('opens the chat in which an agent answers', async () => {
    serve({
      'GET /git/status': [],
      'GET /agent/sessions': { threads: [{ id: 'c1', name: 'Release plan' }], active_id: '', busy_thread_id: '' },
      'GET /agent/messages': [], 'PATCH /agent/sessions/c1': {},
    });
    const { router } = await rail({ collapsed: false }, '/plan');
    useAgentsStore().all = [{ kind: 'chat', id: 'c1', activity: 'agent-session', started_at: minutesAgo(1) }];
    await nextTick();
    control(/^Chat\. Answering in “Release plan”/).click();
    await settle();
    expect(router.currentRoute.value.path).toBe('/chat');
    expect(useChatStore().open).toBe('c1');
  });

  it('marks new tasks until the board was on screen', async () => {
    const tasks = useTaskStore();
    const { host, router } = await rail({ collapsed: false }, '/plan');
    const dot = () => host.querySelector('.page-sign');
    tasks.replace([task('a', 'backlog')]);
    await nextTick();
    expect(dot(), 'the first list is not news').toBeNull();
    tasks.replace([task('a', 'backlog'), task('b', 'backlog')]);
    await nextTick();
    expect(dot()).not.toBeNull();
    await router.push('/board');
    await router.push('/plan');
    await settle();
    expect(dot()).toBeNull();
  });

  it('opens the search', async () => {
    await rail({ collapsed: false });
    control('Search and run commands').click();
    expect(useUiStore().showPalette).toBe(true);
  });
});
