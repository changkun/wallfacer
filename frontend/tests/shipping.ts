// What the shipping page shows, for the tests about it.
import type { ShippingChange, ShippingPull } from '../src/api/types.gen';
import type { Coming, Page, Repository } from '../src/shipping/facts';
import ShippingPage from '../src/shipping/ShippingPage.vue';
import { useTaskStore } from '../src/stores/tasks';
import ConfirmDialog from '../src/ui/ConfirmDialog.vue';
import { serve, settle, show, stores, wordsOf, type Answer, type Answers } from './page';

export const minutesAgo = (n: number) => new Date(Date.now() - n * 60_000).toISOString();
export const commit = (n: number) => String(n).repeat(40);

type Pull = ShippingPull;
export const aPull = (over: Partial<Pull> = {}): Pull => ({
  number: 8, title: 'Quote in a reply', url: 'https://github.example/octo/tally/pull/8', author: 'anna', draft: false, head: commit(9),
  checks: { state: 'passed', passed: 5, failed: 0, running: 0, no_result: 0 }, asked_by: [], waits_for_me: false, conflict: false, behind: false, ready: false, auto: false, queue: null,
  reviews: 0, comments: 0, tell: false, update: false, continue: false, ...over,
});
export const work = (title: string, over: Partial<Coming> = {}): Coming => ({ repository: 'tally', task: { id: title, title }, place: 0, pull: null, waits: false, ...over });
export const aChange = (title: string, n: number, over: Partial<ShippingChange> = {}): ShippingChange => ({ task: null, title, commit: commit(n), came_with: commit(n), at: minutesAgo(10), author: 'Anna Berg', commits: 1, pull: 0, breaking: false, entries: [], ...over });
export const aRepository = (over: Partial<Repository> = {}): Repository => ({
  folder: '/code/tally', name: 'tally', branch: 'main', url: 'https://github.example/octo/tally', known_at: minutesAgo(1), checks: 'passed', failure: null,
  waiting: [
    aChange('New logo', 3, { task: { id: 't1', title: 'New logo' }, at: minutesAgo(5), checks: 'running' }),
    aChange('fix a typo', 2, { at: minutesAgo(180), checks: 'passed' }),
    aChange('Smaller menus', 1, { task: { id: 't2', title: 'Smaller menus' }, commits: 4, at: minutesAgo(200), checks: 'passed' }),
  ],
  waiting_next: '', waiting_total: 6, by_tag: true, releasing: false, next: ['v0.7.1', 'v0.8.0', 'v1.0.0'], releasable: commit(2), deployed: [],
  releases: [{ tag: 'v0.7.0', at: '2026-10-02T10:00:00Z', tasks: 31, url: '', commits: 40, kinds: [] }], releases_total: 1, command: '', failed_release: null, ...over,
});
export const aPage = (over: Partial<Page> = {}): Page => ({ repositories: [aRepository()], coming: [], others: [], others_total: 0, ...over });

// With the questions that it asks, which the frame shows for every page.
const Shown = { components: { ShippingPage, ConfirmDialog }, template: '<ShippingPage /><ConfirmDialog />' };

/** Shows the page over a server that answers with page, and with answers to the rest. */
export async function openShipping<Call extends string>(page: Answer<'GET /shipping'>, answers?: Answers<Call>, at = '/shipping') {
  const pinia = stores();
  const server = serve({ 'GET /shipping': page, 'GET /shipping/proposals': { proposals: [] }, 'GET /production': { sources: [], errors: [], older: [] }, 'GET /shipping/runs': { runs: [] }, 'GET /shipping/hooks': { runs: [] }, 'GET /shipping/release': { version: 'v0.7.1', notes: '- Fix a typo\n- Smaller menus' } }, answers);
  useTaskStore().replace([]);
  const { router } = await show(Shown, { pinia, at });
  return { ...server, router };
}

/** Presses a line of the page beside its controls. */
export async function pressLine(name: string) {
  const line = [...document.querySelectorAll<HTMLElement>('.ship-row')].find((row) => wordsOf(row.querySelector('.ship-row__name')!) === name);
  if (!line) throw new Error(`there is no line ${name}`);
  line.click();
  await settle();
}
