// What holds for the head of every page of the console.
import { beforeAll, expect, it, vi } from 'vitest';
import { RouterView } from 'vue-router';
import { aPage } from '../../tests/shipping';
import { aSpec, aTree } from '../../tests/specs';
import { withProjects } from '../../tests/projects';
import { press, serve, settle, show, stores, windowIs, wordsOf } from '../../tests/page';
import { routes } from '../router';
import { useTaskStore } from '../stores/tasks';
import { PAGES } from './nav';
import BottomBar from './BottomBar.vue';
import Topbar from './Topbar.vue';

vi.mock('react', async () => (await import('../../tests/excalidraw')).react);
vi.mock('react-dom/client', async () => (await import('../../tests/excalidraw')).reactDom);
vi.mock('@excalidraw/excalidraw/index.css', () => ({}));
vi.mock('@excalidraw/excalidraw', async () => (await import('../../tests/excalidraw')).excalidraw);

const Console = { components: { BottomBar, RouterView, Topbar }, template: '<Topbar /><RouterView /><BottomBar />' };
const texts = (selector: string) => [...document.querySelectorAll(selector)].map(wordsOf);

// Their files take longer than a test may.
beforeAll(() => Promise.all(routes.map(async (r) => (r.component as (() => Promise<unknown>) | undefined)?.())), 60_000);

/** Opens a page with little in it: one spec, and nothing else that it asks for. */
async function open(address: string) {
  const pinia = stores();
  serve({ 'GET /shipping': aPage(), 'GET /specs/tree': aTree({ '/srv/app': [aSpec('specs/export.md')] }), 'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: '' } });
  useTaskStore().replace([]);
  const shown = await show(Console, { pinia, at: address, routes });
  await withProjects();
  await vi.waitFor(() => { expect(document.querySelector('[aria-busy="true"]')).toBeNull(); });
  await settle();
  return shown;
}

// The page of the inbox is not built yet.
it.each(PAGES.filter((p) => p.id !== 'inbox').map(({ label, to }) => [label, to]))('%s has one heading, says its name once, and has the choice of projects where it is one of theirs', async (label, to) => {
  await open(to);
  expect(texts('h1')).toHaveLength(1);
  const name = wordsOf(document.querySelector('.topbar__name [aria-current], .topbar__name:not(:has([aria-current]))')!);
  expect(['Usage', 'Agents'].includes(label) ? 'Settings' : label).toBe(name);
  expect(texts('main :is(h1, h2, h3), [role="main"] :is(h1, h2, h3)')).not.toContain(name);
  expect(texts('header [aria-haspopup="menu"]').includes('All projects')).toBe(['Board', 'Plan', 'Notes'].includes(label));
});

const barAtTheFoot = () => document.querySelector('nav[aria-label="Main pages"]');

it.each([
  ['/files?file=/srv/app/main.go', 'All files', '/files'], ['/notes/n1', 'All notes', '/notes'],
  ['/shipping/commit?folder=/srv/app&commit=abc', 'Shipping', '/shipping'], ['/shipping/review?folder=/srv/app&number=7', 'Shipping', '/shipping'], ['/whiteboard', 'Ideas', '/notes'], ['/artifacts?file=/kept/one/pages/plan.html', 'All artifacts', '/artifacts'],
])('%s is one thing on a phone, from which “%s” leads back', async (address, back, to) => {
  windowIs(390);
  const { router } = await open(address);
  expect(barAtTheFoot()).toBeNull();
  await press(back, document.querySelector('header')!);
  expect(router.currentRoute.value.path).toBe(to);
  await vi.waitFor(() => { expect(barAtTheFoot()).not.toBeNull(); });
});

it.each([
  ['/notes/n1', 'All notes', '/notes'], ['/settings?tab=agents&workflow=implement', 'Agents', '/settings?tab=agents'],
  ['/shipping/commit?folder=/srv/app&commit=abc', 'Shipping', '/shipping'], ['/shipping/review?folder=/srv/app&number=7', 'Shipping', '/shipping'],
])('%s has taken the place of its list in a wide window too, and “%s” leads back', async (address, back, to) => {
  windowIs(1400);
  const { router } = await open(address);
  const link = document.querySelector<HTMLElement>('header .topbar__over')!;
  expect(wordsOf(link)).toBe(back);
  await press(back, document.querySelector('header')!);
  expect(router.currentRoute.value.fullPath).toBe(to);
  await vi.waitFor(() => { expect(document.querySelector('.topbar__over')).toBeNull(); });
});

it('goes on a phone from an agent back to all of them, and from there to the settings', async () => {
  windowIs(390);
  const { router } = await open('/settings?tab=agents&agent=planner');
  expect(document.querySelector('.topbar__name')).toBeNull();
  await press('Agents', document.querySelector('header')!);
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents');
  await press('Settings', document.querySelector('header')!);
  await vi.waitFor(() => { expect(barAtTheFoot()).not.toBeNull(); });
});
