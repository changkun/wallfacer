import { beforeEach, expect, test, vi } from 'vitest';
import { fieldAtFoot, withFoot } from '../../../tests/foot';
import type { PullReading, PullToReview } from '../../api/types.gen';
import { useToastStore } from '../../ui/toast';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textIn, windowIs, wordsOf } from '../../../tests/page';
import ReviewPage from './ReviewPage.vue';

const DIFF = [
  'diff --git a/a.go b/a.go', '--- a/a.go', '+++ b/a.go', '@@ -7,3 +7,3 @@', ' func run() {', '-\tonce()', '+\tretry()', ' }',
  'diff --git a/b.go b/b.go', '--- a/b.go', '+++ b/b.go', '@@ -1 +1,2 @@', ' package b', '+var n = 3', '',
].join('\n');
const aPull = (over: Partial<PullToReview> = {}): PullToReview => ({
  number: 8, title: 'Retry in the queue', url: 'https://github.example/pull/8', author: 'bob', text: 'It retries.', head: 'h1', mine: false, diff: DIFF, ...over,
});
const aReading = (over: Partial<PullReading> = {}): PullReading => ({
  head: 'h1', state: 'done', since: '2026-12-27T10:00:00Z', summary: 'A job runs again after it failed.', refuted: 1,
  findings: [
    { path: 'a.go', line: 8, title: 'It never ends', text: 'Nothing counts the tries.' },
    { path: 'c.go', line: 40, title: 'The caller expects one run', text: 'It counts them.' },
  ],
  ...over,
});

let pinia: ReturnType<typeof stores>;
let server: ReturnType<typeof serve>;
beforeEach(() => {
  pinia = stores();
  server = serve({ 'GET /shipping/review': aPull(), 'GET /shipping/review/reading': { reading: null }, 'POST /shipping/review': { status: 'ok' } });
});
const AT = '/shipping/review?folder=/code/tally&number=8';
const open = () => show(ReviewPage, { pinia, at: AT });
const again = () => { document.body.replaceChildren(); pinia = stores(); return open(); };
const parts = (el: Element) => [...el.children].map(wordsOf).filter(Boolean).join(' ');
const said = () => parts(document.querySelector('[aria-label="Agent review"]')!);
const comments = () => [...document.querySelectorAll('[aria-label="Comments"] li > :first-child')].map(parts);

test('a person comments on a line, decides, and posts', async () => {
  const { router } = await open();
  expect(document.querySelector('h1')!.textContent).toBe('Retry in the queue');
  expect(document.body.textContent).toContain('bob · 2 files, 2 lines added, 1 removed');
  expect(server.calls[0].query).toEqual({ folder: '/code/tally', number: '8' });
  expect((control('Post') as HTMLButtonElement).disabled).toBe(true);

  await press('Comment on line 8');
  await fill(field('Comment on line 8'), 'How often?');
  await press('OK');
  expect(comments()).toEqual(['How often? a.go:8']);
  await fill(field('Review text'), 'One question.');
  await press('Request changes');
  await press('Post with 1 comment');
  expect(server.sent('POST /shipping/review')).toEqual([{
    folder: '/code/tally', number: 8, head: 'h1', verdict: 'changes', text: 'One question.', comments: [{ path: 'a.go', line: 8, removed: true, text: 'How often?' }],
  }]);
  expect(useToastStore().toasts.at(-1)!.message).toBe('Review posted on GitHub');
  expect(router.currentRoute.value.path).toBe('/shipping');
  await again();
  expect(textIn(field('Review text'))).toBe('');
  expect(comments()).toEqual([]);
});

test('what agents find becomes a part of the review once', async () => {
  server.answers({ 'GET /shipping/review/reading': { reading: aReading() } });
  await open();
  expect(said()).toBe('A job runs again after it failed. 2 problems found and added to your review. A second check ruled out 1 more.');
  expect(comments()).toEqual(['It never ends a.go:8']);
  expect(textIn(field('Review text'))).toBe('`c.go:40`: The caller expects one run\n\nIt counts them.');

  await press('Remove the comment on a.go, line 8');
  await fill(field('Review text'), 'Fine.');
  await again();
  expect(comments()).toEqual([]);
  expect(textIn(field('Review text'))).toBe('Fine.');
  await press('Approve');
  await press('Post');
  expect(server.sent('POST /shipping/review')).toEqual([{ folder: '/code/tally', number: 8, head: 'h1', verdict: 'approve', text: 'Fine.', comments: [] }]);
});

test('agents read it on request, and the page follows them', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  const working = aReading({ state: 'looking', since: new Date(Date.now() - 150_000).toISOString(), summary: '', findings: [], refuted: 0 });
  server.answers({ 'POST /shipping/review/reading': { reading: working } });
  await open();
  await press('Review with agents');
  expect(server.sent('POST /shipping/review/reading')).toEqual([{ folder: '/code/tally', number: 8 }]);
  expect(said()).toBe('An agent is reviewing the changes · 2m 30s');

  // What the person writes meanwhile stays.
  await press('Comment on line 9');
  await fill(field('Comment on line 9'), 'Mine');
  await press('OK');
  await fill(field('Review text'), 'My text.');
  server.answers({ 'GET /shipping/review/reading': { reading: { ...working, state: 'checking' } } });
  vi.advanceTimersByTime(4000);
  await settle();
  expect(said()).toContain('Another agent is checking the findings');
  server.answers({ 'GET /shipping/review/reading': { reading: aReading({ refuted: 0 }) } });
  vi.advanceTimersByTime(4000);
  await settle();
  expect(said()).toBe('A job runs again after it failed. 2 problems found and added to your review.');
  expect(comments()).toEqual(['It never ends a.go:8', 'Mine a.go:9']);
  // In front of it, so that whoever is writing can go on.
  expect(textIn(field('Review text'))).toBe('`c.go:40`: The caller expects one run\n\nIt counts them.\n\nMy text.');
  const asked = server.calls.length;
  vi.advanceTimersByTime(8000);
  await settle();
  expect(server.calls.length).toBe(asked);
  vi.useRealTimers();
});

test('after new commits, agents can read it again, and their old findings go', async () => {
  server.answers({ 'GET /shipping/review/reading': { reading: aReading() } });
  await open();
  await press('Comment on line 2');
  await fill(field('Comment on line 2'), 'Why three?');
  await press('OK');
  server.answers({ 'GET /shipping/review': aPull({ head: 'h2', diff: DIFF.replace('retry()', 'retry(3)').replace('var n = 3', 'var m = 3') }) });
  server.answers({ 'POST /shipping/review/reading': { reading: aReading({ head: 'h2', since: '2026-12-27T11:00:00Z', findings: [], refuted: 0, summary: 'It retries three times.' }) } });
  await again();
  expect(said()).toContain('New commits since this review.');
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
  await press('Review again');
  expect(said()).toBe('It retries three times. No problems found.');
  expect(comments()).toEqual(['Why three? b.go:2']);
  await press('Post');
  expect(server.sent('POST /shipping/review')).toMatchObject([{ head: 'h2', text: '`b.go:2`: Why three?', comments: [] }]);
});

test('agents who read once more do not say the same twice', async () => {
  const unchecked = aReading({ problem: 'limit', refuted: 0 });
  server.answers({ 'GET /shipping/review/reading': { reading: unchecked } });
  server.answers({ 'POST /shipping/review/reading': { reading: { ...unchecked, since: '2026-12-27T11:00:00Z', problem: undefined, findings: [unchecked.findings[0]] } } });
  await open();
  // The person adds something to what the agents say, on the line and in the text.
  await press(/^It never ends/);
  await press('Edit comment');
  await fill(field('Comment on line 8'), 'It never ends\n\nNothing counts the tries.\n\nI saw it, too.');
  await press('OK');
  await fill(field('Review text'), '`c.go:40`: The caller expects one run\n\nIt counts them.\n\nMy text.');
  await press('Review again');
  expect(textIn(field('Review text'))).toBe('My text.');
  await press('Edit comment');
  expect(textIn(field('Comment on line 8'))).toBe('It never ends\n\nNothing counts the tries.\n\nI saw it, too.');
});

test('agents read newer commits than the page shows', async () => {
  server.answers({ 'POST /shipping/review/reading': { reading: aReading({ head: 'h2', findings: [{ path: 'a.go', line: 8, title: 'Three are not enough', text: 'It gives up.' }] }) } });
  await open();
  server.answers({ 'GET /shipping/review': aPull({ head: 'h2', diff: DIFF.replace('retry()', 'retry(3)') }) });
  await press('Review with agents');
  expect(said()).not.toContain('New commits since this review.');
  expect(comments()).toEqual(['Three are not enough a.go:8']);
  expect(textIn(field('Review text'))).toBe('');
});

test.each([
  [aReading({ state: 'failed', problem: 'limit', findings: [], summary: '' }), 'The agent review failed. The agent is at its usage limit. Try again later. Review again'],
  [aReading({ problem: 'no_agent', refuted: 0 }), 'A job runs again after it failed. 2 problems found and added to your review. Not checked a second time. The model is not connected. Choose another one in Settings › Models. Review again'],
  [aReading({ findings: [], refuted: 2 }), 'A job runs again after it failed. No problems found. A second check ruled out 2.'],
])('how a reading ended', async (reading, want) => {
  server.answers({ 'GET /shipping/review/reading': { reading } });
  await open();
  expect(said()).toBe(want);
});

test('what goes wrong is said, and nothing is lost', async () => {
  server.answers({ 'POST /shipping/review': new Refusal(409, 'GitHub rejected the review.', 'pull_review_not_posted', { output: 'Line could not be resolved' }) });
  server.answers({ 'POST /shipping/review/reading': new Refusal(429, 'GitHub takes no more requests for a while.') });
  await open();
  await press('Review with agents');
  expect(alerts()).toEqual(['The agent review was not started. GitHub takes no more requests for a while.']);
  await fill(field('Review text'), 'Fine.');
  await press('Post');
  expect(alerts().at(-1)).toContain('The review was not posted. GitHub rejected the review.');
  expect(textIn(field('Review text'))).toBe('Fine.');
});

test('one of the person, and one that cannot be loaded', async () => {
  server.answers({ 'GET /shipping/review': aPull({ mine: true, text: '' }) });
  await open();
  expect(() => control('Approve')).toThrow();
  server.answers({ 'GET /shipping/review': new Refusal(404, 'This pull request is not open any more.') });
  await again();
  expect(document.querySelector('h1')!.textContent).toBe('Pull request #8');
  expect(alerts()[0]).toContain('The pull request could not be loaded. This pull request is not open any more.');
});

test('a phone has the review at its foot, and a comment in its place while it is written', async () => {
  windowIs(390);
  await show(withFoot(ReviewPage), { pinia, at: AT });
  expect(fieldAtFoot()).toBe(field('Review text'));
  expect(document.querySelectorAll('.diff-line')).toHaveLength(0);
  await press('a.go');
  await press('Comment on line 8');
  expect(fieldAtFoot()).toBe(field('Comment on line 8'));
  await fill(field('Comment on line 8'), 'How often?');
  await press('OK');
  expect(fieldAtFoot()).toBe(field('Review text'));
  await press('Approve');
  await press('Post with 1 comment');
  expect(server.sent('POST /shipping/review')).toMatchObject([{ verdict: 'approve', comments: [{ text: 'How often?' }] }]);
});
