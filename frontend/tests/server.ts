// The whole console of a server, at the address that the browser asked for.
import { createHead } from '@unhead/vue/client';
import { afterEach } from 'vitest';
import { createApp, type App } from 'vue';
import { createMemoryHistory, createRouter } from 'vue-router';
import type { Profile } from '../src/api/types';
import ServerApp from '../src/server/ServerApp.vue';
import { routes } from '../src/server/routes';
import { Refusal, serve, settle, stores, type Answers } from './page';

export const ADA: Profile = {
  id: 'ada', name: 'Ada', email: 'ada@example.test', open: 'acme',
  organizations: [{ slug: 'acme', name: 'Acme', role: 'owner' }, { slug: 'chess', name: 'Chess club', role: 'member' }],
};

export const nobody = new Refusal(401, 'You are not signed in.', 'signed_out');

let apps: App[] = [];
afterEach(() => { for (const app of apps) app.unmount(); apps = []; });

/** Opens address. Unless answers say something else, Ada is signed in. */
export async function open<Call extends string>(address: string, answers?: Answers<Call>) {
  const pinia = stores();
  const server = serve({
    'GET /api/me/profile': ADA,
    'GET /api/signin': [{ id: 'google', name: 'Google' }, { id: 'company', name: 'Company' }],
    'GET /api/o/acme/boards': { boards: [] }, 'GET /api/o/chess/boards': { boards: [] },
    'GET /api/o/acme/members': [], 'GET /api/o/acme/invitations': [], 'GET /api/o/chess/members': [],
  }, answers);
  // The files of the pages are there before anybody goes from one to another.
  await Promise.all(routes.map((r) => (r.component as () => Promise<unknown>)()));
  const router = createRouter({ history: createMemoryHistory(), routes });
  await router.push(address);
  const app = createApp(ServerApp).use(pinia).use(router).use(createHead());
  apps.push(app);
  app.mount(document.body.appendChild(document.createElement('div')));
  await settle();
  return { ...server, at: () => router.currentRoute.value.fullPath };
}

export const words = () => document.body.textContent!.replace(/\s+/g, ' ').trim();
