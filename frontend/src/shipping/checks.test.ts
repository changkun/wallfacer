import { expect, test, vi } from 'vitest';
import { alerts, control, press, Refusal, settle, wordsOf, type Answers } from '../../tests/page';
import type { Check, CheckState, PullReviews } from '../api/types.gen';
import { aPage, aPull, aRepository, commit, minutesAgo, openShipping as open, work } from '../../tests/shipping';
import { useToastStore } from '../ui/toast';
import type { Page } from './facts';

const check = (id: number, name: string, state: CheckState, over: Partial<Check> = {}): Check => ({ id, name, state, required: false, text: '', url: `https://github.example/job/${id}`, ...over });
const CHECKS = { checks: [
  check(42, 'test', 'failed', { required: true, started_at: '2026-01-02T10:00:00Z', ended_at: '2026-01-02T10:03:20Z' }),
  check(0, 'preview', 'failed', { text: 'Build failed' }), check(41, 'lint', 'passed'),
] };
const broken = aPull({ checks: { state: 'failed', passed: 1, failed: 2, running: 0, no_result: 0 }, merge: 'now' });
const checks = () => [...document.querySelectorAll('.check')].map((li) => [...li.children].map(wordsOf).filter(Boolean).join(' '));

/** Opens the page with what goes its way without the person. */
async function onItsWay<Call extends string>(page: Page, answers?: Answers<Call>) {
  const server = await open(page, answers);
  await press(/^On the way/);
  return server;
}
const withChecks = aPage({ others: [work('', { task: null, pull: broken })], others_total: 1 });

test('a row opens for its checks, and a failed one for the end of its log', async () => {
  const server = await onItsWay(withChecks, {
    'GET /shipping/checks': CHECKS, 'GET /shipping/checks/42/log': { log: '--- FAIL: TestSum' },
  });
  await press(/^Checks of Quote in a reply/);
  expect(server.calls.find((c) => c.call === 'GET /shipping/checks')!.query).toEqual({ folder: '/code/tally', commit: commit(9), pull: '8' });
  // A check of another service has no log here and cannot be run again from here.
  expect(checks()).toEqual(['test 3m 20s · required Log Run again', 'preview Build failed', 'lint']);
  await press('Log');
  expect(document.querySelector('pre')!.textContent).toBe('--- FAIL: TestSum');
  await press('Log');
  expect(document.querySelector('pre')).toBeNull();
});

test('a check runs again, and the page follows', async () => {
  let again = false;
  const server = await onItsWay(withChecks, {
    'GET /shipping/checks': () => (again ? { checks: [check(42, 'test', 'running')] } : CHECKS),
    'POST /shipping/checks/42/rerun': () => { again = true; return { status: 'ok' }; },
  });
  await press(/^Checks of Quote in a reply/);
  const asked = server.calls.filter((c) => c.call === 'GET /shipping').length;
  await press('Run again');
  expect(server.sent('POST /shipping/checks/42/rerun')).toEqual([{ folder: '/code/tally' }]);
  expect(checks()).toEqual(['test']);
  expect(server.calls.filter((c) => c.call === 'GET /shipping').length).toBe(asked + 1);
});

test('checks that run are asked for again until they have ended', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  try {
    let state: CheckState = 'running';
    const server = await onItsWay(withChecks, { 'GET /shipping/checks': () => ({ checks: [check(42, 'test', state)] }) });
    await press(/^Checks of Quote in a reply/);
    const asked = async () => {
      vi.advanceTimersByTime(30_000);
      await settle();
      return server.calls.filter((c) => c.call === 'GET /shipping/checks').length;
    };
    expect(await asked()).toBe(2);
    state = 'passed';
    expect(await asked()).toBe(3);
    expect(await asked()).toBe(3);
  } finally {
    vi.useRealTimers();
  }
});

test('the checks of a branch that fails are one press away', async () => {
  const failure = { commit: commit(3), subject: 'store: one lock', since: minutesAgo(20), tasks: [], others: false, repair: null };
  const server = await open(aPage({ repositories: [aRepository({ failure })] }), { 'GET /shipping/checks': CHECKS });
  await press('Checks', document.querySelector('[aria-label="main fails"]')!);
  expect(server.calls.find((c) => c.call === 'GET /shipping/checks')!.query).toEqual({ folder: '/code/tally', commit: commit(3) });
  expect(checks()[0]).toContain('test');
});

const others = (merge?: 'now' | 'queue' | 'when_ready', over = {}): Page => aPage({ others: [work('', { task: null, pull: aPull({ ready: true, merge, ...over }) })], others_total: 1 });

test('a merge happens after a question, at the commit that was seen', async () => {
  const server = await onItsWay(others('now'), { 'POST /shipping/merge': { status: 'ok' } });
  await press('Merge');
  expect(document.querySelector('[role="alertdialog"], [role="dialog"]')!.textContent).toContain('Merge #8 into main?');
  await press('Merge', document.querySelector('[role="alertdialog"], [role="dialog"]')!);
  expect(server.sent('POST /shipping/merge')).toEqual([{ folder: '/code/tally', number: 8, head: commit(9), way: 'now' }]);
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['#8 was merged']);
});

test('what GitHub does later needs no question', async () => {
  const server = await onItsWay(others('queue'), { 'POST /shipping/merge': { status: 'ok' } });
  await press('Add to queue');
  expect(server.sent('POST /shipping/merge')).toMatchObject([{ way: 'queue' }]);
});

test('a refused merge says why', async () => {
  await onItsWay(others('when_ready'), { 'POST /shipping/merge': new Refusal(409, 'GitHub did not merge the pull request.') });
  await press('Merge when ready');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['#8 was not merged. GitHub did not merge the pull request.']);
});

test('nothing is offered to merge that has failed, or that waits for this person', async () => {
  await onItsWay(others('when_ready', { checks: broken.checks }));
  expect(() => control('Merge when ready')).toThrow();
  document.body.innerHTML = '';
  await open(others('now', { waits_for_me: true }));
  expect(() => control('Merge')).toThrow();
  expect(control('Review')).toBeTruthy();
  expect(alerts()).toEqual([]);
});

test('a row opens for its reviews, above the checks', async () => {
  const reviews: PullReviews = { told: [], reviews: [{ id: 'R1', author: 'bob', known: false, changes: false, approves: true, text: 'Nice', url: '', at: minutesAgo(5), comments: [] }] };
  const server = await onItsWay(aPage({ coming: [work('New logo', { pull: aPull({ reviews: 1, review: 'approved' }) })] }), { 'GET /shipping/reviews': reviews, 'GET /shipping/checks': CHECKS });
  await press(/^Reviews and checks of New logo/);
  expect(server.calls.find((c) => c.call === 'GET /shipping/reviews')!.query).toEqual({ folder: '/code/tally', number: '8' });
  for (const text of ['bob approved', '5m ago', 'Nice']) expect(wordsOf(document.querySelector('.reviews')!)).toContain(text);
  expect(checks().length).toBeGreaterThan(0);
});
