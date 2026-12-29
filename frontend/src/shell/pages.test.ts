// What holds for the head of every page of the console.
import { beforeAll, expect, it, vi } from 'vitest';
import { RouterView } from 'vue-router';
import { aPage } from '../../tests/shipping';
import { aSpec, aTree } from '../../tests/specs';
import { withProjects } from '../../tests/projects';
import { serve, settle, show, stores, wordsOf } from '../../tests/page';
import { routes } from '../router';
import { useTaskStore } from '../stores/tasks';
import { PAGES, showsProjects } from './nav';
import Topbar from './Topbar.vue';

vi.mock('react', async () => (await import('../../tests/excalidraw')).react);
vi.mock('react-dom/client', async () => (await import('../../tests/excalidraw')).reactDom);
vi.mock('@excalidraw/excalidraw/index.css', () => ({}));
vi.mock('@excalidraw/excalidraw', async () => (await import('../../tests/excalidraw')).excalidraw);

const Console = { components: { RouterView, Topbar }, template: '<Topbar /><RouterView />' };
const texts = (selector: string) => [...document.querySelectorAll(selector)].map(wordsOf);

// Their files take longer than a test may.
beforeAll(() => Promise.all(routes.map(async (r) => (r.component as (() => Promise<unknown>) | undefined)?.())), 60_000);

/** Opens a page with little in it: one spec, and nothing else that it asks for. */
async function open(address: string) {
  const pinia = stores();
  serve({ 'GET /shipping': aPage(), 'GET /specs/tree': aTree({ '/srv/app': [aSpec('specs/export.md')] }), 'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: '' } });
  useTaskStore().replace([]);
  await show(Console, { pinia, at: address, routes });
  await withProjects();
  await vi.waitFor(() => { expect(document.querySelector('[aria-busy="true"]')).toBeNull(); });
  await settle();
}

it.each(PAGES.map(({ label, to }) => [label, to]))('%s has one heading, says its name once, and has the choice of projects where it is one of theirs', async (label, to) => {
  await open(to);
  expect(texts('h1')).toHaveLength(1);
  const name = wordsOf(document.querySelector('.topbar__name')!);
  expect(label === 'Analytics' ? 'Settings' : label).toBe(name);
  expect(texts('main :is(h1, h2, h3), [role="main"] :is(h1, h2, h3)')).not.toContain(name);
  expect(texts('header [aria-haspopup="menu"]').includes('All projects')).toBe(showsProjects(to));
});
