import { beforeEach, expect, test } from 'vitest';
import type { TaskRecord } from '../../api/types';
import type { ShippingStageName, ShippingStageState } from '../../api/types.gen';
import type { Way } from '../../shipping/way';
import { alerts, control, fill, press, Refusal, serve, show, stores, wordsOf, type Answers } from '../../../tests/page';
import { useToastStore } from '../../ui/toast';
import { aPull, commit } from '../../../tests/shipping';
import { aTask } from '../../../tests/task';
import TaskShipping from './TaskShipping.vue';

const stage = (name: ShippingStageName, state: ShippingStageState, of?: string) => ({ name, state, of });
const aWay = (over: Partial<Way>): Way => ({ folder: '/code/tally', repository: 'tally', branch: 'main', commit: '', place: 0, pull: null, stages: [], ...over });
const NONE = { repositories: [{ repository: 'o/r', branch: 'task/1', pull_request: null, unknown: false }], offered: true };

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function open<Call extends string>(ways: Way[] | (() => Way[]), answers?: Answers<Call>, task: Partial<TaskRecord> = {}) {
  const server = serve({ 'GET /tasks/t1/shipping': () => ({ ways: typeof ways === 'function' ? ways() : ways }), 'GET /tasks/t1/pr': NONE }, answers);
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
  expect(control('#8').getAttribute('href')).toBe('https://github.example/octo/tally/pull/8');
  expect(says()).not.toContain('Create pull request');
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
  reviews: [{
    id: 'R1', author: 'anna', known: true, changes: true, approves: false, text: 'Two things', url: 'https://x/r1', at: '2026-01-02T10:00:00Z', comments: [
      { thread: 'T1', resolved: false, path: 'store.go', line: 42, text: 'Use a map', url: 'https://x/c1' },
      { thread: 'T2', resolved: true, path: 'main.go', line: 0, text: 'Typo', url: 'https://x/c2' },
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

test('an answer that GitHub does not take stays in its field', async () => {
  await open([inReview], { 'POST /shipping/reviews/answer': new Refusal(409, 'GitHub did not take the answer.') });
  await press('Comment');
  await fill(document.querySelector('[aria-label="Comment on the pull request"]')!, 'Ready');
  await press('Post');
  expect(alerts()).toEqual(['The reply was not posted. GitHub did not take the answer.']);
  expect(document.querySelector('[aria-label="Comment on the pull request"]')!.textContent).toContain('Ready');
});

test('work is accepted for a pull request', async () => {
  const server = await open([], { 'POST /tasks/t1/done': {} });
  await press('Create pull request');
  expect(server.sent('POST /tasks/t1/done')).toEqual([{ pull_request: true }]);
});

test('work that is not accepted says why', async () => {
  await open([], { 'POST /tasks/t1/done': new Refusal(409, 'The task does not wait for you any more.') });
  await press('Create pull request');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The task was not changed. The task does not wait for you any more.']);
});

test('one that was closed can be opened again', async () => {
  await open([aWay({ stages: [stage('pull', 'failed'), stage('branch', 'ahead')] })]);
  expect(stages()[0]).toBe('Pull request Closed without merging');
  expect(control('Create pull request')).toBeTruthy();
});

test.each([
  ['would go into one by itself', { offered: false }, {}],
  ['is at work', {}, { status: 'in_progress' as const }],
])('work that %s is not offered one', async (_, answer, task) => {
  await open([], { 'GET /tasks/t1/pr': { ...NONE, ...answer } }, task);
  expect(says()).not.toContain('ull request');
});

test('without a connection it tells how to get one', async () => {
  await open([], { 'GET /tasks/t1/pr': new Refusal(401, 'Not connected', 'github_not_connected') });
  expect(says()).toContain('Connect GitHub to open pull requests.');
  expect(alerts()).toEqual([]);
});

test('what is merged already has no pull request to open', async () => {
  await open([aWay({ commit: commit(3), stages: [stage('branch', 'done')] })], {}, { status: 'done' });
  expect(says()).not.toContain('pull request');
});
