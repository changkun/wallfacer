// The whole console as a server hands it out: the frame with a page in it, at
// the address the browser asked for.
import { beforeEach, expect, it } from 'vitest';
import { createHead } from '@unhead/vue/client';
import { createApp, type App as VueApp } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import { aWorkspace, openWorkspace, serve, settle, stores } from '../tests/page';
import App from './App.vue';
import { routes } from './router';

let app: VueApp;
beforeEach(() => () => app.unmount());

async function open(address: string, ...folders: string[]) {
  const pinia = stores();
  openWorkspace('');
  const server = serve({
    'GET /api/config': {}, 'GET /api/workspaces': { workspaces: folders.length ? [{ id: 'one', name: '', folders }] : [], folder_window: true },
    'POST /api/workspaces/one/open': aWorkspace('one', folders), 'GET /tasks': [],
  });
  const router = createRouter({ history: createMemoryHistory(), routes });
  await router.push(address);
  app = createApp(App).use(pinia).use(router).use(createHead()).directive('scrollfade', {});
  app.mount(document.body.appendChild(document.createElement('div')));
  await settle();
  return { router, server };
}

const text = () => document.querySelector('.app-main')?.textContent ?? '';

it('shows a page inside the frame', async () => {
  await open('/nope', '/srv/site');
  expect(document.querySelector('nav[aria-label="Pages"]')).not.toBeNull();
  expect(text()).toContain('Page not found');
});

it('asks for a folder where a page needs a workspace and none is open', async () => {
  const { router } = await open('/dashboard');
  expect(router.currentRoute.value.path).toBe('/board');
  expect(text()).toContain('Which folder should the agents work in?');
});

it('asks nothing about a workspace while there is none', async () => {
  const { server } = await open('/board');
  expect(server.calls.map((c) => c.call).sort()).toEqual(['GET /api/config', 'GET /api/organizations', 'GET /api/workspaces']);
});
