import { beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick, ref } from 'vue';
import type { Task } from '../api/types';
import { useInboxStore } from '../inbox/inbox';
import { useTaskStore } from '../stores/tasks';
import { useDockStore } from '../terminal/dock';
import { useOneThing, usePartsAtFoot } from '../ui/bar';
import { anItem, inboxOf } from '../../tests/inbox';
import { control, FakeStream, openWorkspace, press, serve, settle, show, stores, textsIn, windowIs, wordsOf } from '../../tests/page';
import AppLayout from './AppLayout.vue';
import BottomBar from './BottomBar.vue';

const task = (id: string, status: string) => ({ id, status, title: id, updated_at: '', created_at: '' }) as Task;

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  serve({});
  windowIs(390);
});
const bar = () => document.querySelector<HTMLElement>('nav[aria-label="Main pages"]');
const names = (all: Iterable<Element>) => [...all].map((e) => e.getAttribute('aria-label'));
const entries = () => names(bar()!.querySelectorAll('a, button'));
const current = () => names(bar()!.querySelectorAll('[aria-current]'));

describe('the bar at the foot of a phone', () => {
  it('leads to the main pages with one press, and marks the one on screen', async () => {
    const { router } = await show(BottomBar, { pinia, at: '/board' });
    expect(entries()).toEqual(['Inbox', 'Projects', 'Board', 'Schedule', 'More']);
    expect(current()).toEqual(['Board']);
    await press('Projects');
    expect(router.currentRoute.value.path).toBe('/projects');
    expect(current()).toEqual(['Projects']);
  });

  it.each([
    ['/projects/first', 'Projects'], ['/projects/p1?chat=c1', 'Projects'], ['/inbox', 'Inbox'],
    ['/plan?view=map', 'More'], ['/notes', 'More'], ['/shipping', 'More'], ['/settings?tab=agents', 'More'],
  ])('marks for %s the entry that leads there: %s', async (at, name) => {
    await show(BottomBar, { pinia, at });
    expect(current()).toEqual([name]);
  });

  it('counts what waits for the person at the Inbox, and nothing that runs', async () => {
    const server = serve({ 'GET /api/inbox': inboxOf(anItem('b'), anItem('c')) });
    useTaskStore().replace([task('a', 'in_progress')]);
    await show(BottomBar, { pinia, at: '/schedule' });
    expect(entries()).toEqual(['Inbox, 2 waiting', 'Projects', 'Board', 'Schedule', 'More']);
    expect(control('Inbox, 2 waiting').textContent).toBe('2');
    server.answers({ 'GET /api/inbox': inboxOf() });
    await useInboxStore().reload();
    expect(control('Inbox').textContent).toBe('');
  });

  it('has icons alone, whose names a pointer shows', async () => {
    await show(BottomBar, { pinia, at: '/schedule' });
    expect(bar()!.textContent).toBe('');
    expect([...bar()!.querySelectorAll('a, button')].map((e) => [e.getAttribute('title'), e.querySelectorAll('svg').length])).toEqual(entries().map((name) => [name, 1]));
  });

  it('marks new tasks at the board with a dot', async () => {
    await show(BottomBar, { pinia, at: '/schedule' });
    const tasks = useTaskStore();
    tasks.replace([task('a', 'backlog')]);
    await nextTick();
    tasks.replace([task('a', 'backlog'), task('b', 'backlog')]);
    await nextTick();
    expect(entries()).toEqual(['Inbox', 'Projects', 'Board, New tasks', 'Schedule', 'More']);
  });

  it.each([
    [{ behind_count: 2 }, 'More, Commits to sync'],
    [{ ahead_count: 1 }, 'More, Commits to sync'],
    [{}, 'More'],
    [{ ahead_count: 1, has_remote: false }, 'More'],
  ])('tells at More that commits wait to be synced: %o', async (state, name) => {
    openWorkspace();
    serve({ 'GET /git/status': [{ path: '/srv/app', name: 'app', is_git_repo: true, branch: 'main', has_remote: true, ahead_count: 0, behind_count: 0, behind_main_count: 0, ...state }] });
    await show(BottomBar, { pinia, at: '/board' });
    expect(entries().at(-1)).toBe(name);
  });

  it('goes on telling so while the page is open, without a sidebar that would ask', async () => {
    openWorkspace();
    const folder = { path: '/srv/app', name: 'app', is_git_repo: true, branch: 'main', has_remote: true, ahead_count: 0, behind_count: 0, behind_main_count: 0 };
    serve({ 'GET /git/status': [folder] });
    await show(BottomBar, { pinia, at: '/board' });
    expect(entries().at(-1)).toBe('More');
    FakeStream.of('/git/stream').send('message', [{ ...folder, behind_count: 1 }]);
    await settle();
    expect(entries().at(-1)).toBe('More, Commits to sync');
  });

  it('has the place of the sidebar, which a wide window has', async () => {
    const navigation = async (width: number) => {
      windowIs(width);
      const { host } = await show(AppLayout, { pinia, at: '/board' });
      return ['nav[aria-label="Main pages"]', 'aside[aria-label="Navigation"]'].map((part) => !!host.querySelector(part));
    };
    expect(await navigation(390)).toEqual([true, false]);
    expect(await navigation(1200)).toEqual([false, true]);
  });

  it('is away while the page shows one thing', async () => {
    const open = ref(true);
    await show({ components: { BottomBar }, setup() { useOneThing(() => open.value); }, template: '<BottomBar />' }, { pinia });
    expect(bar()).toBeNull();
    open.value = false;
    await nextTick();
    expect(bar()).not.toBeNull();
  });

  it('leads to the parts of a thing that has some, while that is open', async () => {
    const open = ref('work');
    const Thing = {
      components: { BottomBar }, template: '<BottomBar />',
      setup() {
        useOneThing(() => true);
        usePartsAtFoot(() => ({ label: 'Project', parts: [{ id: 'chat', label: 'Chat', icon: 'chat' }, { id: 'work', label: 'Work', icon: 'board', waits: 2 }], open: open.value, choose: (id) => { open.value = id; } }));
      },
    };
    await show(Thing, { pinia });
    expect(bar()).toBeNull();
    const tiles = () => [...document.querySelectorAll('nav[aria-label="Project"] button')].map((e) => [e.getAttribute('aria-label') ?? wordsOf(e as HTMLElement), e.getAttribute('aria-current')]);
    expect(tiles()).toEqual([['Chat', null], ['Work, 2 waiting', 'true']]);
    await press('Chat');
    expect([open.value, tiles()[0]]).toEqual(['chat', ['Chat', 'true']]);
  });

  it('is away while the keyboard is up, and keeps its place', async () => {
    const seen = Object.assign(new EventTarget(), { height: 844, scale: 1 });
    vi.stubGlobal('visualViewport', seen);
    vi.spyOn(document.documentElement, 'clientHeight', 'get').mockReturnValue(844);
    await show(BottomBar, { pinia });
    const goesTo = async (height: number, scale = 1) => {
      Object.assign(seen, { height, scale });
      seen.dispatchEvent(new Event('resize'));
      await nextTick();
      return bar()!.parentElement!.classList.contains('at-bottom--away');
    };
    expect(await goesTo(500)).toBe(true);
    expect(await goesTo(844)).toBe(false);
    expect(await goesTo(780), 'the browser shows its own bars').toBe(false);
    expect(await goesTo(422, 2), 'the page is enlarged').toBe(false);
  });

  it('makes room for the terminal, and the navigation is at the top then', async () => {
    await show(AppLayout, { pinia, at: '/board' });
    expect(bar()).not.toBeNull();
    expect(() => control('Navigation')).toThrow();
    useDockStore().openPanel('terminal');
    await settle();
    expect(bar()).toBeNull();
    await press('Navigation');
    // No bar is there that would have them.
    expect(textsIn(document.querySelector('[role="dialog"] nav')!)).toContain('Inbox Projects Board Schedule Ideas Library Plan Shipping');
  });
});
