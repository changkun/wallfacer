import { beforeEach, describe, expect, it } from 'vitest';
import { createMemoryHistory, createRouter } from 'vue-router';
import { routes } from '../router';
import { rememberRoute } from './home';

const TASK = 'b4e13ac4-8bd6-46f5-a470-c7a31d53f0f6';

// The pages themselves are not loaded: these tests are about addresses.
async function open(address: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: routes.map((r) => ('component' in r ? { ...r, component: { template: '<div />' } } : r)) as never,
  });
  router.afterEach(rememberRoute);
  await router.push(address);
  return router;
}

beforeEach(() => localStorage.clear());

describe('the bare address', () => {
  it('leads to the page of the first project on the first visit', async () => {
    expect((await open('/')).currentRoute.value.path).toBe('/projects/first');
  });

  it('leads to the page the person left, with what was open on it', async () => {
    await open('/plan?spec=specs/local/a.md');
    expect((await open('/')).currentRoute.value.fullPath).toBe('/plan?spec=specs/local/a.md');
  });

  it('keeps the workspace a link names', async () => {
    await open('/shipping?ws=one');
    expect((await open('/?ws=two')).currentRoute.value.fullPath).toBe('/shipping?ws=two');
  });

  it('leads there with the reason why a sign-in failed', async () => {
    await open('/shipping');
    expect((await open('/?auth_error=invalid_token')).currentRoute.value.fullPath).toBe('/shipping?auth_error=invalid_token');
  });

  it('is never where an unknown page is remembered', async () => {
    await open('/nope');
    expect((await open('/')).currentRoute.value.path).toBe('/projects/first');
  });
});

describe('the board', () => {
  it('has an address of its own, whatever the last page was', async () => {
    await open('/settings');
    expect((await open('/board')).currentRoute.value.path).toBe('/board');
  });

  it.each([`/?task=${TASK}`, `/#${TASK}`])('opens the task of an old link: %s', async (link) => {
    await open('/settings');
    expect((await open(link)).currentRoute.value.fullPath).toBe(`/board?task=${TASK}`);
  });

  it('opens the spec of an old link', async () => {
    expect((await open('/#plan/specs/local/a.md')).currentRoute.value.fullPath).toBe('/plan?spec=specs/local/a.md');
  });
});
