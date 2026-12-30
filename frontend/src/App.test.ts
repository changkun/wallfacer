// The whole console as a server hands it out: the frame with a page in it, at
// the address the browser asked for.
import { beforeEach, expect, it, vi } from 'vitest';
import { createHead } from '@unhead/vue/client';
import { createApp, type App as VueApp } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import { alerts, aWorkspace, field, fill, openWorkspace, press, Refusal, serve, settle, stores, type Answers } from '../tests/page';
import App from './App.vue';
import { routes } from './router';

let app: VueApp;
beforeEach(() => () => app.unmount());

async function open<Call extends string>(address: string, folders: string[] = [], answers?: Answers<Call>) {
  const pinia = stores();
  openWorkspace('');
  const server = serve({
    'GET /api/config': {}, 'GET /api/workspaces': { workspaces: folders.length ? [{ id: 'one', name: '', folders }] : [], folder_window: true },
    'POST /api/workspaces/one/open': aWorkspace('one', folders), 'GET /tasks': [],
  }, answers);
  const router = createRouter({ history: createMemoryHistory(), routes });
  await router.push(address);
  app = createApp(App).use(pinia).use(router).use(createHead()).directive('scrollfade', {});
  app.mount(document.body.appendChild(document.createElement('div')));
  await settle();
  return { router, server };
}

const text = () => document.querySelector('.app-main')?.textContent ?? '';

it('shows a page inside the frame', async () => {
  await open('/nope', ['/srv/site']);
  expect(document.querySelector('nav[aria-label="Pages"]')).not.toBeNull();
  expect(text()).toContain('Not found');
});

it('asks for a folder where a page needs a workspace and none is open', async () => {
  const { router } = await open('/dashboard');
  expect(router.currentRoute.value.path).toBe('/board');
  expect(text()).toContain('Open folder…');
});

it('asks nothing about a workspace while there is none', async () => {
  const { server } = await open('/board');
  expect([...new Set(server.calls.map((c) => c.call))].sort()).toEqual(['GET /api/config', 'GET /api/inbox', 'GET /api/organizations', 'GET /api/workspaces']);
});

// The sidebar has the button for the theme, and a phone and this page have no sidebar.
it('follows the theme that another tab has chosen, on a page without the sidebar too', async () => {
  await open('/connect');
  const elsewhere = (newValue: string) => { localStorage.setItem('wallfacer-theme', newValue); window.dispatchEvent(new StorageEvent('storage', { key: 'wallfacer-theme', newValue })); };
  for (const theme of ['dark', 'light']) {
    elsewhere(theme);
    expect(document.documentElement.dataset.theme).toBe(theme);
  }
});

it('lets another device in with the code that the camera has read', async () => {
  const went = vi.spyOn(window.location, 'replace').mockImplementation(() => {});
  const { server, router } = await open('/connect#ABCDEFGH', ['/srv/site'], { 'POST /api/devices/connect': null });
  expect(server.sent('POST /api/devices/connect')).toEqual([{ code: 'ABCDEFGH' }]);
  expect(went).toHaveBeenCalledWith('/');
  // The code is good once, and no address to keep. Nothing of the console was asked for.
  expect(router.currentRoute.value.fullPath).toBe('/connect');
  expect(server.calls.map((c) => c.call)).toEqual(['POST /api/devices/connect']);
  went.mockRestore();
});

it('asks a device that was shut out for a code, and goes on where it was', async () => {
  const went = vi.spyOn(window.location, 'replace').mockImplementation(() => {});
  const { server } = await open('/board?task=t1', ['/srv/site'], {
    'POST /api/devices/connect': new Refusal(403, 'This code is wrong or has ended.', 'device_code_wrong'),
    'GET /api/config': new Refusal(401, 'Access needs a key.', 'unauthorized'),
  });
  expect(document.querySelector('nav')).toBeNull();
  expect(document.querySelector('h1')!.textContent).toBe('Connect device');
  await fill(field('Code'), 'abcd-efgh');
  await press('Connect');
  expect(alerts()).toEqual(['This device is not connected. This code is wrong or has ended.']);
  expect(went).not.toHaveBeenCalled();
  server.answers({ 'POST /api/devices/connect': null });
  await press('Connect');
  expect(server.sent('POST /api/devices/connect')).toEqual([{ code: 'abcd-efgh' }, { code: 'abcd-efgh' }]);
  expect(went).toHaveBeenCalledWith('/board?task=t1');
  went.mockRestore();
});
