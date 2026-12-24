import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick } from 'vue';
import type { Task } from '../api/types';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { control, serve, settle, show, stores } from '../../tests/page';
import AppRail from './AppRail.vue';
import { NAV_GROUPS } from './nav';

const task = (id: string, status: string) => ({ id, status, title: id, updated_at: '', created_at: '' }) as Task;

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  serve({ 'GET /api/git/status': [] });
});
const rail = (props: { collapsed: boolean; connState?: string }, at = '/board') =>
  show(AppRail, { pinia, props: { connState: 'ok', ...props }, at });

describe('the rail', () => {
  it('links every page and marks the one on screen', async () => {
    const { host } = await rail({ collapsed: false }, '/plan?spec=a.md');
    for (const page of NAV_GROUPS.flatMap((g) => g.items)) {
      expect(host.querySelector(`[data-nav="${page.id}"]`)?.getAttribute('href')).toBe(page.to);
    }
    const current = [...host.querySelectorAll('[aria-current="page"]')].map((a) => a.getAttribute('data-nav'));
    expect(current).toEqual(['plan']);
  });

  it('names the pages in a tooltip once it is folded', async () => {
    const { host } = await rail({ collapsed: true });
    expect(host.querySelector('[data-nav="plan"]')!.getAttribute('title')).toBe('Plan');
    expect(host.querySelector('.lu-ps')).toBeNull();
  });

  it('counts the tasks that run or need the person, and says which', async () => {
    const tasks = useTaskStore();
    const { host } = await rail({ collapsed: false }, '/plan');
    tasks.setTasks([task('a', 'in_progress'), task('b', 'waiting'), task('c', 'failed'), task('d', 'backlog')]);
    await nextTick();
    const count = host.querySelector('[data-nav="board"] .nav-count')!;
    expect(count.textContent).toBe('3');
    expect(count.getAttribute('aria-label')).toBe('1 running, 1 waiting, 1 failed');
  });

  it('marks new tasks until the board was on screen', async () => {
    const tasks = useTaskStore();
    const { host, router } = await rail({ collapsed: false }, '/plan');
    const dot = () => host.querySelector('.nav-dot');
    tasks.setTasks([task('a', 'backlog')]);
    await nextTick();
    expect(dot(), 'the first list is not news').toBeNull();
    tasks.setTasks([task('a', 'backlog'), task('b', 'backlog')]);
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
