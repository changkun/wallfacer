// The whole console as a server hands it out: the frame with a page in it, at
// the address the browser asked for.
import { beforeEach, expect, it } from 'vitest';
import { createHead } from '@unhead/vue/client';
import { createApp, type App as VueApp } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import { serve, settle, stores } from '../tests/page';
import App from './App.vue';
import { routes } from './router';

let app: VueApp;
beforeEach(() => () => app.unmount());

async function open(address: string, config: Record<string, unknown>) {
  const pinia = stores();
  serve({ 'GET /api/config': config, 'GET /api/workspaces': [], 'GET /api/tasks': [] });
  const router = createRouter({ history: createMemoryHistory(), routes });
  await router.push(address);
  app = createApp(App).use(pinia).use(router).use(createHead()).directive('scrollfade', {});
  app.mount(document.body.appendChild(document.createElement('div')));
  await settle();
  return router;
}

const text = () => document.querySelector('.app-main')?.textContent ?? '';

it('shows a page inside the frame', async () => {
  await open('/nope', { workspace_id: 'one', workspaces: ['/srv/site'] });
  expect(document.querySelector('nav[aria-label="Pages"]')).not.toBeNull();
  expect(text()).toContain('Page not found');
});

it('asks for a folder where a page needs a workspace and none is open', async () => {
  const router = await open('/dashboard', { workspaces: [] });
  expect(router.currentRoute.value.path).toBe('/board');
  expect(text()).toContain('Which folder should the agents work in?');
});
