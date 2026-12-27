import { beforeEach, expect, test, vi } from 'vitest';
import type { PullReading, PullToReview } from '../../api/types.gen';
import type { Full } from '../../api/types';
import { useToastStore } from '../../ui/toast';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textIn, wordsOf } from '../../../tests/page';
import ReviewPage from './ReviewPage.vue';

const DIFF = [
  'diff --git a/a.go b/a.go', '--- a/a.go', '+++ b/a.go', '@@ -7,3 +7,3 @@', ' func run() {', '-\tonce()', '+\tretry()', ' }',
  'diff --git a/b.go b/b.go', '--- a/b.go', '+++ b/b.go', '@@ -1 +1,2 @@', ' package b', '+var n = 3', '',
].join('\n');
const aPull = (over: Partial<Full<PullToReview>> = {}): Full<PullToReview> => ({
  number: 8, title: 'Retry in the queue', url: 'https://github.example/pull/8', author: 'bob', text: 'It retries.', head: 'h1', mine: false, diff: DIFF, ...over,
});
const aReading = (over: Partial<Full<PullReading>> = {}): Full<PullReading> => ({
  head: 'h1', state: 'done', since: '2026-12-27T10:00:00Z', summary: 'A job runs again after it failed.', refuted: 1,
  findings: [
    { path: 'a.go', line: 8, title: 'It never ends', text: 'Nothing counts the tries.' },
    { path: 'c.go', line: 40, title: 'The caller expects one run', text: 'It counts them.' },
  ],
  ...over,
});

let pinia: ReturnType<typeof stores>;
let answers: Record<string, unknown>;
beforeEach(() => {
  pinia = stores();
  answers = { 'GET /shipping/review': aPull(), 'GET /shipping/review/reading': { reading: null }, 'POST /shipping/review': { status: 'ok' } };
});
const AT = '/shipping/review?folder=/code/tally&number=8';
const open = () => show(ReviewPage, { pinia, at: AT });
const again = () => { document.body.replaceChildren(); pinia = stores(); return open(); };
const parts = (el: Element) => [...el.children].map(wordsOf).filter(Boolean).join(' ');
const said = () => parts(document.querySelector('[aria-label="What agents say"]')!);
const comments = () => [...document.querySelectorAll('[aria-label="Comments"] li > :first-child')].map(parts);

test('a person comments on a line, decides, and posts', async () => {
  const server = serve(answers);
  const { router } = await open();
  expect(document.querySelector('h1')!.textContent).toBe('Retry in the queue');
  expect(document.body.textContent).toContain('bob · 2 files, 2 lines added, 1 removed');
  expect(server.calls[0].query).toEqual({ folder: '/code/tally', number: '8' });
  expect((control('Post') as HTMLButtonElement).disabled).toBe(true);

  await press('Comment on line 8');
  await fill(field('Comment on line 8'), 'How often?');
  await press('OK');
  expect(comments()).toEqual(['How often? a.go:8']);
  await fill(field('Text of the review'), 'One question.');
  await press('Ask for changes');
  await press('Post with 1 comment');
  expect(server.sent('POST /shipping/review')).toEqual([{
    folder: '/code/tally', number: 8, head: 'h1', verdict: 'changes', text: 'One question.', comments: [{ path: 'a.go', line: 8, removed: true, text: 'How often?' }],
  }]);
  expect(useToastStore().toasts.at(-1)!.message).toBe('The review is on GitHub.');
  expect(router.currentRoute.value.path).toBe('/shipping');
  await again();
  expect(textIn(field('Text of the review'))).toBe('');
  expect(comments()).toEqual([]);
});

test('what agents find becomes a part of the review once', async () => {
  answers['GET /shipping/review/reading'] = { reading: aReading() };
  const server = serve(answers);
  await open();
  expect(said()).toBe('A job runs again after it failed. 2 faults found, now in your review. 1 more did not hold up when another agent checked.');
  expect(comments()).toEqual(['It never ends a.go:8']);
  expect(textIn(field('Text of the review'))).toBe('`c.go:40`: The caller expects one run\n\nIt counts them.');

  await press('Remove the comment on a.go, line 8');
  await fill(field('Text of the review'), 'Fine.');
  await again();
  expect(comments()).toEqual([]);
  expect(textIn(field('Text of the review'))).toBe('Fine.');
  await press('Approve');
  await press('Post');
  expect(server.sent('POST /shipping/review')).toEqual([{ folder: '/code/tally', number: 8, head: 'h1', verdict: 'approve', text: 'Fine.', comments: [] }]);
});

test('agents read it on request, and the page follows them', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  const working = aReading({ state: 'looking', since: new Date(Date.now() - 150_000).toISOString(), summary: '', findings: [], refuted: 0 });
  answers['POST /shipping/review/reading'] = { reading: working };
  const server = serve(answers);
  await open();
  await press('Have agents read it');
  expect(server.sent('POST /shipping/review/reading')).toEqual([{ folder: '/code/tally', number: 8 }]);
  expect(said()).toBe('An agent looks for faults · 2m 30s');

  // What the person writes meanwhile stays.
  await press('Comment on line 9');
  await fill(field('Comment on line 9'), 'Mine');
  await press('OK');
  await fill(field('Text of the review'), 'My text.');
  answers['GET /shipping/review/reading'] = { reading: { ...working, state: 'checking' } };
  vi.advanceTimersByTime(4000);
  await settle();
  expect(said()).toContain('Another agent checks what was found');
  answers['GET /shipping/review/reading'] = { reading: aReading({ refuted: 0 }) };
  vi.advanceTimersByTime(4000);
  await settle();
  expect(said()).toBe('A job runs again after it failed. 2 faults found, now in your review.');
  expect(comments()).toEqual(['It never ends a.go:8', 'Mine a.go:9']);
  // In front of it, so that whoever is writing can go on.
  expect(textIn(field('Text of the review'))).toBe('`c.go:40`: The caller expects one run\n\nIt counts them.\n\nMy text.');
  const asked = server.calls.length;
  vi.advanceTimersByTime(8000);
  await settle();
  expect(server.calls.length).toBe(asked);
  vi.useRealTimers();
});

test('after new commits, agents can read it again, and their old findings go', async () => {
  answers['GET /shipping/review/reading'] = { reading: aReading() };
  serve(answers);
  await open();
  await press('Comment on line 2');
  await fill(field('Comment on line 2'), 'Why three?');
  await press('OK');
  answers['GET /shipping/review'] = aPull({ head: 'h2', diff: DIFF.replace('retry()', 'retry(3)').replace('var n = 3', 'var m = 3') });
  answers['POST /shipping/review/reading'] = { reading: aReading({ head: 'h2', since: '2026-12-27T11:00:00Z', findings: [], refuted: 0, summary: 'It retries three times.' }) };
  const server = serve(answers);
  await again();
  expect(said()).toContain('There are new commits since.');
  // Both lines are other lines now, so what was said about them is posted with the text.
  expect((control(/^Why three/) as HTMLButtonElement).disabled).toBe(true);
  const changes = () => document.querySelector('.pull__changes')!.textContent;
  expect(changes()).not.toContain('Why three?');
  await press('Comment on line 2');
  await fill(field('Comment on line 2'), 'Why m?');
  await press('OK');
  expect(changes()).toContain('Why m?');
  expect(comments()).toEqual(['It never ends a.go:8', 'Why three? b.go:2', 'Why m? b.go:2']);
  await press(/^Why m/);
  await press('Remove the comment on b.go, line 2', document.querySelector('[aria-label="Comments"] li:last-child')!);
  await press('Read it again');
  expect(said()).toBe('It retries three times. No faults found.');
  expect(comments()).toEqual(['Why three? b.go:2']);
  await press('Post');
  expect(server.sent('POST /shipping/review')).toMatchObject([{ head: 'h2', text: '`b.go:2`: Why three?', comments: [] }]);
});

test('agents who read once more do not say the same twice', async () => {
  const unchecked = aReading({ problem: 'limit', refuted: 0 });
  answers['GET /shipping/review/reading'] = { reading: unchecked };
  answers['POST /shipping/review/reading'] = { reading: { ...unchecked, since: '2026-12-27T11:00:00Z', problem: undefined, findings: [unchecked.findings[0]] } };
  serve(answers);
  await open();
  // The person adds something to what the agents say, on the line and in the text.
  await press(/^It never ends/);
  await press('Change the comment');
  await fill(field('Comment on line 8'), 'It never ends\n\nNothing counts the tries.\n\nI saw it, too.');
  await press('OK');
  await fill(field('Text of the review'), '`c.go:40`: The caller expects one run\n\nIt counts them.\n\nMy text.');
  await press('Read it again');
  expect(textIn(field('Text of the review'))).toBe('My text.');
  await press('Change the comment');
  expect(textIn(field('Comment on line 8'))).toBe('It never ends\n\nNothing counts the tries.\n\nI saw it, too.');
});

test('agents read newer commits than the page shows', async () => {
  answers['POST /shipping/review/reading'] = { reading: aReading({ head: 'h2', findings: [{ path: 'a.go', line: 8, title: 'Three are not enough', text: 'It gives up.' }] }) };
  serve(answers);
  await open();
  answers['GET /shipping/review'] = aPull({ head: 'h2', diff: DIFF.replace('retry()', 'retry(3)') });
  await press('Have agents read it');
  expect(said()).not.toContain('There are new commits since.');
  expect(comments()).toEqual(['Three are not enough a.go:8']);
  expect(textIn(field('Text of the review'))).toBe('');
});

test.each([
  [aReading({ state: 'failed', problem: 'limit', findings: [], summary: '' }), 'It was not read. The agent is at its usage limit. Try again later. Read it again'],
  [aReading({ problem: 'no_agent', refuted: 0 }), 'A job runs again after it failed. 2 faults found, now in your review. Nobody checked this a second time. The model for this is not ready. Choose another one in Settings > Models. Read it again'],
  [aReading({ findings: [], refuted: 2 }), 'A job runs again after it failed. No faults found. 2 did not hold up when another agent checked.'],
])('how a reading ended', async (reading, want) => {
  answers['GET /shipping/review/reading'] = { reading };
  serve(answers);
  await open();
  expect(said()).toBe(want);
});

test('what goes wrong is said, and nothing is lost', async () => {
  answers['POST /shipping/review'] = new Refusal(409, 'GitHub did not take the review.', 'pull_review_not_posted', { output: 'Line could not be resolved' });
  answers['POST /shipping/review/reading'] = new Refusal(429, 'GitHub takes no more requests for a while.');
  serve(answers);
  await open();
  await press('Have agents read it');
  expect(alerts()).toEqual(['No agent reads it. GitHub takes no more requests for a while.']);
  await fill(field('Text of the review'), 'Fine.');
  await press('Post');
  expect(alerts().at(-1)).toContain('The review was not posted. GitHub did not take the review.');
  expect(textIn(field('Text of the review'))).toBe('Fine.');
});

test('one of the person, and one that cannot be loaded', async () => {
  answers['GET /shipping/review'] = aPull({ mine: true, text: '' });
  serve(answers);
  await open();
  expect(() => control('Approve')).toThrow();
  answers['GET /shipping/review'] = new Refusal(404, 'This pull request is not open any more.');
  await again();
  expect(document.querySelector('h1')!.textContent).toBe('Pull request #8');
  expect(alerts()[0]).toContain('The pull request could not be loaded. This pull request is not open any more.');
});
