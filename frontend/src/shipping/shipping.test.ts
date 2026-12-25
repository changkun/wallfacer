import { beforeEach, expect, test, vi } from 'vitest';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textIn, wordsOf } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { Full } from '../api/types';
import type { ShippingPull } from '../api/types.gen';
import { useTaskStore } from '../stores/tasks';
import type { Coming, Page, Repository } from './facts';
import ShippingPage from './ShippingPage.vue';

const minutesAgo = (n: number) => new Date(Date.now() - n * 60_000).toISOString();
const commit = (n: number) => String(n).repeat(40);

type Pull = Full<ShippingPull>;
const aPull = (over: Partial<Pull> = {}): Pull => ({
  number: 8, title: 'Quote in a reply', url: 'https://github.example/octo/tally/pull/8', author: 'anna', draft: false, head: commit(9),
  checks: { state: 'passed', passed: 5, failed: 0, running: 0, no_result: 0 }, asked_by: [], waits_for_me: false, conflict: false, ready: false, auto: false, queue: null, ...over,
});
const work = (title: string, over: Partial<Coming> = {}): Coming => ({ repository: 'tally', task: { id: title, title }, place: 0, pull: null, ...over });
const aRepository = (over: Partial<Repository> = {}): Repository => ({
  folder: '/code/tally', name: 'tally', branch: 'main', url: 'https://github.example/octo/tally', known_at: minutesAgo(1), checks: 'passed', failure: null,
  waiting: [
    { task: { id: 't1', title: 'New logo' }, title: 'New logo', commit: commit(3), at: minutesAgo(5), checks: 'running' },
    { task: null, title: 'fix a typo', commit: commit(2), at: minutesAgo(180), checks: 'passed' },
    { task: { id: 't2', title: 'Smaller menus' }, title: 'Smaller menus', commit: commit(1), at: minutesAgo(200), checks: 'passed' },
  ],
  waiting_tasks: 2, waiting_total: 6, next: ['v0.7.1', 'v0.8.0', 'v1.0.0'], releasable: commit(2),
  releases: [{ tag: 'v0.7.0', at: '2026-10-02T10:00:00Z', tasks: 31, url: '' }], command: '', ...over,
});
const aPage = (over: Partial<Page> = {}): Page => ({ repositories: [aRepository()], coming: [], others: [], others_total: 0, ...over });

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function open(page: unknown, answers: Parameters<typeof serve>[0] = {}) {
  const server = serve({ 'GET /api/shipping': page, ...answers });
  useTaskStore().replace([]);
  await show(ShippingPage, { pinia, at: '/shipping' });
  return server;
}
const rows = (section: string) => {
  const title = [...document.querySelectorAll('h3')].find((h) => h.textContent === section);
  if (!title) throw new Error(`no section ${section}`);
  return [...title.closest('section')!.querySelectorAll('li')].map((li) => [...li.children].map(wordsOf).filter(Boolean).join(' '));
};
const sections = () => [...document.querySelectorAll('h3')].map((h) => h.textContent);

test('each piece of work says the one thing that matters', async () => {
  const checks = { state: 'running' as const, passed: 2, failed: 0, running: 3, no_result: 0 };
  await open(aPage({
    coming: [
      work('queued', { pull: aPull({ queue: { position: 1, seconds: 350, fails: false } }) }),
      work('broken', { pull: aPull({ checks: { ...checks, state: 'failed', failed: 1 }, review: 'changes_requested', asked_by: ['anna'] }) }),
      work('asked', { pull: aPull({ checks, review: 'changes_requested', asked_by: ['anna', 'bob'] }) }),
      work('conflict', { pull: aPull({ conflict: true, checks }) }),
      work('running', { pull: aPull({ checks }) }),
      work('good', { pull: aPull({ ready: true, review: 'approved' }) }),
      work('in review', { pull: aPull({ review: 'needed' }) }),
      work('checked here', { place: 1, step: 'check' }),
      work('behind it', { place: 2 }),
      work('far behind', { place: 13 }),
    ],
  }));
  expect(rows('On the way to main').map((r) => r.replace(' #8', ''))).toEqual([
    'queued 1st in the merge queue, about 6m',
    'broken 1 of 6 checks failed',
    'asked anna and bob asked for changes',
    'conflict Conflicts with main',
    'running 2 of 5 checks passed',
    'good Approved, 5 checks passed',
    'in review Waits for a review',
    'checked here Is checked here',
    'behind it 2nd in line',
    'far behind 13th in line',
  ]);
  expect(control('queued').getAttribute('href')).toContain('task=queued');
  expect(control('#8 on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally/pull/8');
});

test('a pull request of somebody else opens on its host', async () => {
  await open(aPage({ others: [work('', { task: null, pull: aPull({ title: 'Fix a typo', waits_for_me: true }) })], others_total: 60 }));
  expect(rows('By others')[0]).toBe('Fix a typo #8 anna · Waits for your review Review');
  expect(document.body.textContent).toContain('the last 1 of 60');
  expect(control('Fix a typo').getAttribute('href')).toBe('https://github.example/octo/tally/pull/8');
});

test('what waits for a release, and the releases', async () => {
  await open(aPage());
  expect(document.body.textContent).toContain('2 tasks and 1 other commit since v0.7.0');
  expect(rows('Not released yet')).toEqual(['New logo 33333333 5m ago', 'fix a typo 22222222 3h ago', 'Smaller menus 11111111 3h ago']);
  expect(rows('Released')[0]).toContain('v0.7.0 Oct 2 31 tasks');
  expect(document.body.textContent).toContain('No work is on the way to main.');
});

test('a branch that fails names the work that can be the reason', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [{ id: 't1', title: 'New logo' }], others: true };
  await open(aPage({ repositories: [aRepository({ failure })] }));
  const notice = document.querySelector('[aria-label="main fails"]')!;
  expect(wordsOf(notice)).toMatch(/^main fails since .+33333333 store: one lock · from New logo or a commit without a task$/);
  expect(control('New logo', notice).getAttribute('href')).toContain('task=t1');
});

test('with several repositories each row names its own, and each has its own releases', async () => {
  await open(aPage({
    repositories: [aRepository(), aRepository({ folder: '/code/web', name: 'web', branch: 'trunk', waiting: [], next: [], releases: [] })],
    coming: [work('queued', { place: 1, step: 'publish' }), work('page', { repository: 'web', pull: aPull({ conflict: true }) })],
  }));
  expect(rows('On the way to its branch')).toEqual(['queued tally · Is sent', 'page #8 web · Conflicts with trunk']);
  expect([...document.querySelectorAll('h2')].map((h) => h.textContent)).toEqual(['tally', 'web']);
});

test('a repository without releases shows what is on its branch', async () => {
  await open(aPage({ repositories: [aRepository({ next: [], releases: [] })] }));
  expect(sections()).toEqual(['On main']);
  expect(() => control('Release')).toThrow();
});

test('the reason why GitHub says nothing is given once', async () => {
  await open(aPage({ repositories: [aRepository({ problem: 'not_connected' }), aRepository({ folder: '/code/web', name: 'web', problem: 'not_connected' })] }));
  expect(document.body.textContent!.split('Connect GitHub to see checks')).toHaveLength(2);
  expect(control('Settings').getAttribute('href')).toBe('/settings?tab=github');
});

test('a page that could not be loaded is not called empty', async () => {
  await open(new Refusal(500, 'Git does not answer.'));
  expect(alerts()[0]).toContain('The state of the work could not be loaded. Git does not answer.');
  expect(document.body.textContent).not.toContain('No work is on the way');
});

test('the page is asked again while it is seen, and when a task moves on', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  try {
    const server = await open(aPage());
    const asked = () => server.calls.length;
    expect(asked()).toBe(1);
    vi.advanceTimersByTime(30_000);
    await settle();
    expect(asked()).toBe(2);
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true);
    document.dispatchEvent(new Event('visibilitychange'));
    vi.advanceTimersByTime(300_000);
    await settle();
    expect(asked()).toBe(2);
    hidden.mockRestore();
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(asked()).toBe(3);
    useTaskStore().put(aTask({ id: 't9', status: 'committing' }));
    await settle();
    expect(asked()).toBe(4);
  } finally {
    vi.useRealTimers();
  }
});

test('a release has the newest commit that passed and the next version', async () => {
  const server = await open(aPage(), { 'POST /api/shipping/release': { tag: 'v0.8.0', output: '' } });
  await press('Release');
  expect(textIn(field('Notes'))).toBe('- fix a typo\n- Smaller menus');
  await press('v0.8.0');
  await fill(field('Notes'), 'Menus are smaller.');
  await press('Release v0.8.0');
  expect(server.sent('POST /api/shipping/release')).toEqual([{ folder: '/code/tally', commit: commit(2), version: 'v0.8.0', notes: 'Menus are smaller.' }]);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(server.calls.filter((c) => c.call === 'GET /api/shipping')).toHaveLength(2);
});

test('an older commit can be released, and its notes follow', async () => {
  const server = await open(aPage(), { 'POST /api/shipping/release': { tag: 'v0.7.1', output: '' } });
  await press('Release');
  await press('Commit');
  await press(/^11111111/);
  expect(textIn(field('Notes'))).toBe('- Smaller menus');
  await press('Another');
  expect((control(/^Release ?$/, document.querySelector('[role="dialog"]')!) as HTMLButtonElement).disabled).toBe(true);
  await fill(field('Another version'), '2026.12');
  await press('Release 2026.12');
  expect(server.sent('POST /api/shipping/release')).toMatchObject([{ commit: commit(1), version: '2026.12' }]);
});

test('a command that failed leaves the dialog open with what it said', async () => {
  await open(aPage({ repositories: [aRepository({ command: 'make release VERSION={version}' })] }), {
    'POST /api/shipping/release': new Refusal(409, 'The command ended without making the tag.'),
  });
  await press('Release');
  expect(document.body.textContent).toContain('make release VERSION=v0.7.1 runs in /code/tally');
  expect(() => field('Notes')).toThrow();
  await press('Release v0.7.1');
  expect(alerts().join()).toContain('tally was not released. The command ended without making the tag.');
});

test('nothing can be released while no commit has passed', async () => {
  await open(aPage({ repositories: [aRepository({ releasable: '' })] }));
  const button = control('Release') as HTMLButtonElement;
  expect(button.disabled).toBe(true);
  expect(button.title).toBe('No commit after v0.7.0 has passed its checks');
});
