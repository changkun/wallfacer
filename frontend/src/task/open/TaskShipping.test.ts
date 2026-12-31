import { beforeEach, expect, test } from 'vitest';
import type { TaskRecord } from '../../api/types';
import type { ShippingStageName, ShippingStageState } from '../../api/types.gen';
import type { Way } from '../../shipping/way';
import { alerts, control, fill, press, Refusal, serve, show, stores, wordsOf, type Answers } from '../../../tests/page';
import { aPull, commit } from '../../../tests/shipping';
import { aTask } from '../../../tests/task';
import TaskShipping from './TaskShipping.vue';

const stage = (name: ShippingStageName, state: ShippingStageState, of?: string) => ({ name, state, of });
const aWay = (over: Partial<Way>): Way => ({ folder: '/code/tally', repository: 'tally', branch: 'main', commit: '', place: 0, pull: null, stages: [], ...over });

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function open<Call extends string>(ways: Way[] | (() => Way[]), answers?: Answers<Call>, task: Partial<TaskRecord> = {}) {
  const server = serve({ 'GET /tasks/t1/shipping': () => ({ ways: typeof ways === 'function' ? ways() : ways }) }, answers);
  await show(TaskShipping, { pinia, props: { task: aTask({ id: 't1', status: 'waiting', branch_name: 'task/1', ...task }) } });
  return server;
}
const stages = () => [...document.querySelectorAll('.way__stage')].map((li) => [...li.children].map(wordsOf).filter(Boolean).join(' '));
const says = () => wordsOf(document.body);

test('the stages of a pull request, each with its fact', async () => {
  const checks = { state: 'failed' as const, passed: 3, failed: 1, running: 1, no_result: 0 };
  await open([aWay({
    pull: aPull({ checks, review: 'changes_requested', asked_by: ['anna'], reviews: 1 }),
    stages: [stage('pull', 'done'), stage('pull_checks', 'failed'), stage('review', 'failed'), stage('queue', 'ahead'), stage('branch', 'ahead'), stage('released', 'ahead')],
  })]);
  expect(stages()).toEqual(['Pull request #8', 'Checks 1 of 5 failed', 'Review anna requested changes', 'Queue', 'On main', 'Released']);
  expect(control('Pull request #8 on GitHub').getAttribute('href')).toBe('https://github.example/octo/tally/pull/8');
});

test('a pull request that is behind is updated there', async () => {
  const server = await open([aWay({ pull: aPull({ behind: true, update: true }), stages: [stage('pull', 'done'), stage('branch', 'ahead')] })], { 'POST /tasks/t1/sync': {} });
  expect(stages()).toEqual(['Pull request #8', 'On main After an update']);
  await press('Update');
  expect(server.calls.map((c) => c.call)).toContain('POST /tasks/t1/sync');
});

test('what is on the branch, in a release and in an environment', async () => {
  await open([
    aWay({ commit: commit(3), stages: [stage('branch', 'done'), stage('checks', 'runs'), stage('released', 'waits')] }),
    aWay({ folder: '/code/api', repository: 'api', commit: commit(4), stages: [stage('branch', 'done'), stage('released', 'done', 'v0.8.0'), stage('deployed', 'done', 'production')] }),
  ], {}, { status: 'done' });
  expect([...document.querySelectorAll('h3')].map(wordsOf)).toEqual(['Shipping tally', 'Shipping api']);
  expect(stages()).toEqual(['On main 3333333', 'Checks on main Running', 'Released Not yet', 'On main 4444444', 'Released v0.8.0', 'production Deployed']);
  expect(control('Commit 4444444').getAttribute('href')).toBe(`/shipping/commit?folder=/code/api&commit=${commit(4)}`);
});

test('its place in the line, and what is not known without GitHub', async () => {
  await open([aWay({ place: 2, problem: 'not_connected', stages: [stage('pull', 'ahead'), stage('branch', 'ahead')] })], {}, { status: 'committing' });
  expect(stages()).toEqual(['Pull request', 'On main 2nd in queue']);
  expect(says()).toContain('Connect GitHub to see checks and pull requests.');
});

const REVIEWS = {
  told: ['R1'],
  comments: [],
  reviews: [{
    id: 'R1', author: 'anna', known: true, changes: true, approves: false, text: 'Two things', url: 'https://x/r1', at: '2026-01-02T10:00:00Z', comments: [
      { thread: 'T1', resolved: false, path: 'store.go', line: 42, removed: false, code: 'list = append(list, name)', text: 'Use a map', url: 'https://x/c1', replies: [] },
      { thread: 'T2', resolved: true, path: 'main.go', line: 0, removed: false, code: '', text: 'Typo', url: 'https://x/c2', replies: [] },
    ],
  }],
};
const inReview = aWay({ pull: aPull({ review: 'changes_requested', asked_by: ['anna'], reviews: 1, tell: true }), stages: [stage('pull', 'done'), stage('review', 'failed')] });

test('a review is read, sent to the agent and answered', async () => {
  let told = false;
  const server = await open(() => [told ? { ...inReview, pull: aPull({ ...inReview.pull, tell: false }) } : inReview], {
    'GET /shipping/reviews': REVIEWS, 'POST /shipping/reviews/answer': {}, 'POST /shipping/tell': () => { told = true; return { task: { id: 't1', title: 'Greet' }, works: true }; },
  }, { result: 'It is a map now.' });
  await press('Fix');
  expect(server.sent('POST /shipping/tell')).toEqual([{ folder: '/code/tally', number: 8 }]);
  expect(() => control('Fix')).toThrow();

  await press('Review: anna requested changes');
  expect(says()).toContain('store.go:42');
  expect(says()).toContain('Use a map');
  await press('Reply to the comment on store.go');
  await fill(document.querySelector('[aria-label="Your reply to the comment on store.go"]')!, 'Done');
  await press('Post');
  // The answer to all of it begins with what the agent said about it.
  await press('Reply to anna');
  await press('Post');
  expect(server.sent('POST /shipping/reviews/answer')).toEqual([
    { folder: '/code/tally', number: 8, thread: 'T1', text: 'Done' },
    { folder: '/code/tally', number: 8, text: 'It is a map now.' },
  ]);
  expect(document.querySelector('[aria-label="Your reply to anna"]')).toBeNull();
});

test('a pull request without a review opens for the comments below it', async () => {
  const comments = [{ author: 'cleo', text: 'When is it out?', url: '', at: '2026-01-02T10:00:00Z' }];
  await open([aWay({ pull: aPull({ comments: 1 }), stages: [stage('pull', 'done'), stage('review', 'waits')] })], { 'GET /shipping/reviews': { reviews: [], comments, told: [] } });
  await press('Review: 1 comment');
  expect(wordsOf(document.querySelector('.reviews')!)).toMatch(/^cleo commented.*When is it out\?$/);
});

test.each([[{ reviews: 2, comments: 1 }, '2 reviews, 1 comment'], [{ comments: 2, review: 'needed' as const }, 'Waiting for a review'], [{}, 'Waiting for a review']])('what the line of the review says for %j', async (pull, says) => {
  await open([aWay({ pull: aPull(pull), stages: [stage('pull', 'done'), stage('review', 'waits')] })]);
  expect(stages()[1]).toBe(`Review ${says}`);
});

test('an answer that GitHub does not take stays in its field', async () => {
  await open([inReview], { 'POST /shipping/reviews/answer': new Refusal(409, 'GitHub did not take the reply.') });
  await press('Comment');
  await fill(document.querySelector('[aria-label="Comment on the pull request"]')!, 'Ready');
  await press('Post');
  expect(alerts()).toEqual(['The reply was not posted. GitHub did not take the reply.']);
  expect(document.querySelector('[aria-label="Comment on the pull request"]')!.textContent).toContain('Ready');
});

test('a pull request keeps its number and its page after the merge, in the repository that it belongs to', async () => {
  const ref = (folder: string, number: number, landed: string) => ({ [folder]: { id: `P${number}`, number, url: `https://github.example/octo/pull/${number}`, merged: landed } });
  const merged = [stage('pull', 'done'), stage('branch', 'done')];
  await open([aWay({ commit: commit(3), stages: merged }), aWay({ folder: '/code/api', repository: 'api', commit: commit(4), stages: merged })], {}, {
    status: 'done', merges: [
      { at: '2026-12-24T10:00:00Z', commits: { '/code/tally': commit(1) }, pulls: ref('/code/tally', 8, commit(1)) },
      { at: '2026-12-25T10:00:00Z', commits: { '/code/tally': commit(3), '/code/api': commit(4) }, pulls: { ...ref('/code/tally', 11, commit(3)), ...ref('/code/api', 5, commit(4)) } },
    ],
  });
  expect(stages()).toEqual(['Pull request Merged #11', 'On main 3333333', 'Pull request Merged #5', 'On main 4444444']);
  expect(control('Pull request #11 on GitHub').getAttribute('href')).toBe('https://github.example/octo/pull/11');
});

test('one that GitHub cannot be asked about now is open as far as is known, and not merged', async () => {
  await open([aWay({ problem: 'not_connected', stages: [stage('pull', 'done'), stage('branch', 'ahead')] })], {}, { pulls: { '/code/tally': { id: 'P8', number: 8, url: 'https://github.example/8' } } });
  expect(stages()[0]).toBe('Pull request #8');
});

test('one that was closed says so', async () => {
  await open([aWay({ stages: [stage('pull', 'failed'), stage('branch', 'ahead')] })]);
  expect(stages()[0]).toBe('Pull request Closed without merging');
});

test('work that has landed has its room before it is known where, and other work has none', async () => {
  const lines = () => document.querySelectorAll('.loading-lines').length;
  const merges = [{ at: '2026-12-25T10:00:00Z', commits: { '/code/tally': commit(3) } }];
  const never = () => new Promise<never>(() => { /* It is on its way. */ });
  await open([], { 'GET /tasks/t1/shipping': never } as never, { status: 'done', merges });
  expect([lines(), says()]).toEqual([1, 'Shipping']);
  document.body.replaceChildren();
  await open([], { 'GET /tasks/t1/shipping': never } as never);
  expect([lines(), says()]).toEqual([0, '']);
});

test('what is merged already has no pull request to open', async () => {
  await open([aWay({ commit: commit(3), stages: [stage('branch', 'done')] })], {}, { status: 'done' });
  expect(says()).not.toContain('pull request');
});
