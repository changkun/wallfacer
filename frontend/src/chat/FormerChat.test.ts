// The addresses that chats had while they were a page: each leads to the project of its chat.
import { beforeEach, expect, it } from 'vitest';
import { RouterView } from 'vue-router';
import { aChat, serveChats } from '../../tests/chat';
import { later, Refusal, settle, show, stores } from '../../tests/page';
import { withProjects } from '../../tests/projects';
import { useProjectsStore } from '../projects/projects';
import FormerChat from './FormerChat.vue';

const routes = [{ path: '/chat/:chat?', component: FormerChat }, { path: '/:rest(.*)*', component: { template: '<p>There</p>' } }];
const CHATS = [aChat('a', 'Rail'), aChat('b', 'Monthly report', { project: 'p1' })];

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function open(at: string) {
  await withProjects();
  const { router } = await show(RouterView, { pinia, at, routes });
  await settle();
  return router.currentRoute.value.fullPath;
}

it.each([
  ['/chat?chat=b', '/projects/p1?chat=b'], ['/chat?thread=b', '/projects/p1?chat=b'], ['/chat/b', '/projects/p1?chat=b'], ['/chat?chat=a&view=all', '/projects/first?chat=a'],
  ['/chat?chat=gone', '/projects/first'], ['/chat', '/projects/first'], ['/chat?view=all', '/projects/first'],
])('leads from %s to %s', async (at, to) => {
  serveChats(CHATS);
  expect(await open(at)).toBe(to);
});

it('leads to the chat that was open where the address meant that one', async () => {
  serveChats([CHATS[1], CHATS[0]]);
  expect(await open('/chat?view=chat')).toBe('/projects/p1?chat=b');
});

it('leads to the project that was open last when the address names no chat, and waits for no list', async () => {
  serveChats([], { 'GET /agent/sessions': later().answer as never });
  await withProjects();
  useProjectsStore().wasOpen('p1');
  expect(await open('/chat')).toBe('/projects/p1');
});

it('leads to a project also when the chats cannot be had', async () => {
  serveChats([], { 'GET /agent/sessions': new Refusal(500, 'The file is broken.') });
  expect(await open('/chat?chat=b')).toBe('/projects/first');
});
