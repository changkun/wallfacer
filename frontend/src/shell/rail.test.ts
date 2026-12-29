import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick } from 'vue';
import { RouterView } from 'vue-router';
import type { Task } from '../api/types';
import BoardPage from '../board/BoardPage.vue';
import { useChatStore } from '../chat/chats';
import { useWaitingErrors } from '../production/waiting';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { settingsWith } from '../../tests/models';
import { control, openWorkspace, serve, settle, show, stores } from '../../tests/page';
import { aPage, aRepository, commit, minutesAgo } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import AppRail from './AppRail.vue';
import { SHELF_PAGES, WAY_PAGES } from './nav';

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

  it('counts what waits for the person at Board and Shipping, and not what runs', async () => {
    serve({ 'GET /git/status': [], 'GET /shipping': aPage({ repositories: [aRepository({ failure: { commit: commit(3), subject: 'one lock', since: minutesAgo(9), tasks: [], others: true, repair: null } })] }) });
    const tasks = useTaskStore();
    const { host } = await rail({ collapsed: false }, '/plan');
    const at = (page: string) => { const count = host.querySelector(`[data-nav="${page}"] .nav-count`); return count && [count.textContent, count.getAttribute('aria-label')]; };
    expect(at('board')).toBeNull();
    expect(at('shipping')).toEqual(['1', '1 waiting']);
    tasks.replace([task('a', 'in_progress'), task('b', 'waiting'), task('c', 'failed'), task('d', 'backlog')]);
    useWaitingErrors().count = 2;
    await nextTick();
    expect(at('board')).toEqual(['2', '1 waiting, 1 failed']);
    expect(at('shipping')).toEqual(['3', '3 waiting']);
  });

  it('names what runs with the word of the board, and not while the board is open', async () => {
    serve({ 'GET /git/status': [] });
    openWorkspace();
    useTaskStore().replace([aTask({ id: 'a', title: 'Greet', status: 'in_progress', steps: [{ name: 'Implementation' } as never] })]);
    const work = () => [...document.querySelectorAll<HTMLElement>('.rail-presence-item')].map((a) => a.title);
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

  it('opens the task of an agent at work, also when it is folded', async () => {
    useConfigStore().server = settingsWith();
    useTaskStore().replace([task('a', 'in_progress'), task('b', 'waiting')]);
    const { host, router } = await rail({ collapsed: true }, '/plan');
    const work = [...host.querySelectorAll<HTMLElement>('.rail-presence-item')];
    expect(work.map((a) => a.title)).toEqual(['a\nRunning, Claude']);
    work[0].click();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/board?task=a');
  });

  it('opens the chat in which an agent answers', async () => {
    serve({
      'GET /git/status': [],
      'GET /agent/sessions': { threads: [{ id: 'c1', name: 'Release plan' }], active_id: '', busy_thread_id: 'c1' },
      'GET /agent/messages': [], 'PATCH /agent/sessions/c1': {},
    });
    const { router } = await rail({ collapsed: false }, '/plan');
    control(/^Chat\. Answering in “Release plan”/).click();
    await settle();
    expect(router.currentRoute.value.path).toBe('/chat');
    expect(useChatStore().open).toBe('c1');
  });

  it('marks new tasks until the board was on screen', async () => {
    const tasks = useTaskStore();
    const { host, router } = await rail({ collapsed: false }, '/plan');
    const dot = () => host.querySelector('.nav-dot');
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

  it('is a drawer that leaves with Escape and with a change of page', async () => {
    const ui = useUiStore();
    const { host, router } = await rail({ collapsed: true });
    ui.railOpen = true;
    await settle();
    expect(host.querySelector('.app-rail')!.classList.contains('app-rail--fold'), 'a drawer has its words').toBe(false);
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    expect(ui.railOpen).toBe(false);
    ui.railOpen = true;
    await router.push('/plan');
    await settle();
    expect(ui.railOpen).toBe(false);
  });

  it('opens the search', async () => {
    await rail({ collapsed: false });
    control('Search and run commands').click();
    expect(useUiStore().showPalette).toBe(true);
  });
});
