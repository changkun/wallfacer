import { afterEach, describe, expect, it } from 'vitest';
import { createRouter } from 'vue-router';
import { historyFrom } from './history';

const Page = { template: '<p />' };
const open = async (at: string) => {
  const history = historyFrom(at);
  const router = createRouter({ history, routes: [{ path: '/:page', component: Page }] });
  await router.push(history.location);
  const comes = (to: string) => expect.poll(() => router.currentRoute.value.fullPath).toBe(to);
  return { history, router, comes };
};
let close = () => {};
afterEach(() => close());

describe('the history of the demo', () => {
  it('knows the views before and after the one on screen', async () => {
    const { history, router, comes } = await open('/board');
    close = history.destroy;
    expect(history.state).toMatchObject({ back: null, forward: null });
    await router.push('/inbox');
    await router.push('/settings?tab=models');
    expect(history.state).toMatchObject({ back: '/inbox', forward: null, position: 2 });
    router.back();
    await comes('/inbox');
    expect(history.state).toMatchObject({ back: '/board', forward: '/settings?tab=models' });
    router.forward();
    await comes('/settings?tab=models');
  });

  it('keeps what comes after a view whose address only gets more exact, and drops it for another one', async () => {
    const { history, router, comes } = await open('/board');
    close = history.destroy;
    await router.push('/inbox');
    router.back();
    await comes('/board');
    await router.replace('/board?task=a');
    expect(history.state).toMatchObject({ back: null, forward: '/inbox' });
    router.forward();
    await comes('/inbox');
    router.back();
    await comes('/board?task=a');
    await router.push('/shipping');
    expect(history.state).toMatchObject({ back: '/board?task=a', forward: null });
    router.forward();
    expect(router.currentRoute.value.fullPath).toBe('/shipping');
  });

  it('writes a link as an address behind the #', () => {
    expect(historyFrom('/board').createHref('/inbox')).toBe('#/inbox');
  });
});
