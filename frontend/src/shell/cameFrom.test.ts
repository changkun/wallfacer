// The way back from a page that shows one thing, with the bar of the console over it. The history
// is that of the browser, since the way back depends on it.
import { afterEach, beforeEach, expect, it } from 'vitest';
import { defineComponent, h } from 'vue';
import { createWebHistory, RouterView, type RouterHistory } from 'vue-router';
import { press, serve, settle, show, stores, wordsOf } from '../../tests/page';
import CommitPage from '../shipping/CommitPage.vue';
import ReviewPage from '../shipping/review/ReviewPage.vue';
import PageBar from '../ui/PageBar.vue';

const Console = defineComponent(() => () => [h(PageBar, { name: 'Shipping' }), h(RouterView)]);
const routes = [
  { path: '/shipping/review', component: ReviewPage }, { path: '/shipping/commit', component: CommitPage },
  { path: '/:rest(.*)*', component: { template: '<main>Elsewhere</main>' } },
];
const REVIEW = '/shipping/review?folder=/code/tally&number=8';
const COMMIT = '/shipping/commit?folder=/code/tally&commit=3333333333';

let history: RouterHistory;
beforeEach(() => {
  window.history.replaceState(null, '', '/');
  serve({
    'GET /shipping/review': { number: 8, title: 'Retry in the queue', url: 'https://github.example/pull/8', author: 'bob', text: '', head: 'h1', mine: false, diff: '' },
    'GET /shipping/review/reading': { reading: null }, 'POST /shipping/review': { status: 'ok' },
    'GET /shipping/commit': { commit: '3333333333', came_with: '3333333333', title: 'Retry', author: 'Kim Lee', at: '2026-12-27T10:00:00Z', commits: 1, pull: 0, breaking: false, release: '', text: '', patch: '', cut: false, entries: [], tasks: [] },
  });
});
afterEach(() => history.destroy());

/** Goes through these addresses one after the other, in one tab. */
async function visit(...at: string[]) {
  const pinia = stores();
  history = createWebHistory();
  const { router } = await show(Console, { pinia, at: at[0], routes, history });
  for (const next of at.slice(1)) {
    await router.push(next);
    await settle();
  }
}
const address = () => `${location.pathname}${location.search}`;
const back = () => document.querySelector<HTMLElement>('.topbar__over')!;

it.each([REVIEW, COMMIT])('%s names the page that the person came from, and leads there', async (page) => {
  await visit('/schedule', page);
  expect(wordsOf(back())).toBe('Schedule');
  const steps = window.history.length;
  back().click();
  await expect.poll(address).toBe('/schedule');
  expect(window.history.length).toBe(steps); // Back, and no step more
});

it.each([REVIEW, COMMIT])('%s leads to Shipping for whoever came with its address', async (page) => {
  await visit(page);
  expect(wordsOf(back())).toBe('Shipping');
  back().click();
  await expect.poll(address).toBe('/shipping');
});

it('is taken after a review is posted', async () => {
  await visit('/schedule', REVIEW);
  await press('Approve');
  await expect.poll(address).toBe('/schedule');
});
