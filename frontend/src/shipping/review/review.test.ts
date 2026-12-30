import { beforeEach, expect, test, vi } from 'vitest';
import { fieldAtFoot, withFoot } from '../../../tests/foot';
import type { PullReading, PullToReview } from '../../api/types.gen';
import { useToastStore } from '../../ui/toast';
import { alerts, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, textsIn, windowIs, wordsOf } from '../../../tests/page';
import { aPage, aPull as aPullIn, aRepository } from '../../../tests/shipping';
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
/** The comments that the person has written themselves. */
const comments = () => [...document.querySelectorAll('[aria-label="Comments"] li > :first-child')].map(parts);
const problem = (title: string) => document.querySelector(`[aria-label="Problems"] [aria-label="${title}"]`)!;
/** The line of each problem that is decided, and the name of each that is not. */
const problems = () => [...document.querySelectorAll('[aria-label="Problems"] > li')].map((li) => textsIn(li.querySelector('summary, h3')!));
const changes = () => control(/^Changes/).closest('details')!;
const about = () => wordsOf(document.getElementById('review-about')!);
const posted = () => server.sent('POST /shipping/review');
const reading = (over?: Partial<PullReading>) => server.answers({ 'GET /shipping/review/reading': { reading: aReading(over) } });
const ENDLESS = 'It never ends';
const CALLER = 'The caller expects one run';

test('the changes are behind the review, and a person comments on a line and sends it back', async () => {
  const { router } = await open();
  expect(document.querySelector('h1')!.textContent).toBe('Retry in the queue');
  expect(server.calls[0].query).toEqual({ folder: '/code/tally', number: '8' });
  expect(changes().open).toBe(false);
  expect(wordsOf(control(/^Changes/))).toMatch(/^Changes 2 files ?\+2−1$/);
  expect(['Send back', 'Comment'].map((name) => (control(name) as HTMLButtonElement).disabled)).toEqual([true, true]);

  await press(/^Changes/);
  await press('Comment on line 8');
  await fill(field('Comment on line 8'), 'How often?');
  await press('OK');
  expect(comments()).toEqual(['How often? a.go:8']);
  await fill(field('Review text'), 'One question.');
  expect(about()).toBe('Posts to GitHub with 1 comment');
  await press('Send back');
  expect(posted()).toEqual([{
    folder: '/code/tally', number: 8, head: 'h1', verdict: 'changes', text: 'One question.', comments: [{ path: 'a.go', line: 8, removed: true, text: 'How often?' }],
  }]);
  expect(useToastStore().toasts.at(-1)!.message).toBe('Review posted on GitHub');
  expect(router.currentRoute.value.path).toBe('/shipping');
  await again();
  expect(textIn(field('Review text'))).toBe('');
  expect(comments()).toEqual([]);
});

test('each problem has its place and its lines, and nothing of it is posted before the person keeps it', async () => {
  reading();
  await open();
  expect(said()).toBe('2 problems A job runs again after it failed.');
  expect(wordsOf(problem(ENDLESS))).toMatch(/^It never ends ?a\.go:8 ?7 ?func run\(\) \{ ?8 ?once\(\) ?8 ?retry\(\) ?9 ?\} ?Nothing counts the tries\. ?Keep ?Drop$/);
  // GitHub does not show the line of the other one, so there is no code.
  expect(wordsOf(problem(CALLER))).toMatch(/^The caller expects one run ?c\.go:40 ?It counts them\. ?Keep ?Drop$/);
  expect(about()).toBe('Posts to GitHub · 2 undecided');
  await press('Approve');
  expect(posted()).toEqual([{ folder: '/code/tally', number: 8, head: 'h1', verdict: 'approve', text: '', comments: [] }]);
});

test('a problem that is kept is posted on its line, or named in the text', async () => {
  reading();
  await open();
  await press('Keep', problem(ENDLESS));
  await press('Keep', problem(CALLER));
  expect(problems()).toEqual([`${ENDLESS} Kept`, `${CALLER} Kept`]);
  expect(comments()).toEqual([]); // each has one place on the page
  expect(control('Send back').classList).toContain('sm'); // the next step
  await fill(field('Review text'), 'Two things.');
  await press('Send back');
  expect(posted()).toEqual([{
    folder: '/code/tally', number: 8, head: 'h1', verdict: 'changes', text: `Two things.\n\n\`c.go:40\`: ${CALLER}\n\nIt counts them.`,
    comments: [{ path: 'a.go', line: 8, removed: false, text: `${ENDLESS}\n\nNothing counts the tries.` }],
  }]);
});

test('a decision can be changed, and what is kept can be edited', async () => {
  reading();
  await open();
  await press('Drop', problem(ENDLESS));
  await press('Drop', problem(CALLER));
  expect(problems()).toEqual([`${ENDLESS} Dropped`, `${CALLER} Dropped`]);
  expect(control('Approve').classList).toContain('sm');
  await again();
  expect(problems()).toEqual([`${ENDLESS} Dropped`, `${CALLER} Dropped`]);

  await press(/^It never ends/);
  await press('Keep', problem(ENDLESS));
  await press(/^It never ends/);
  expect(wordsOf(problem(ENDLESS)).split(ENDLESS)).toHaveLength(2); // its title stands there once
  await press('Edit comment', problem(ENDLESS));
  await fill(field('Comment on a.go:8'), 'Please count the tries.');
  await press('OK');
  expect(wordsOf(problem(ENDLESS))).toContain('Please count the tries.');
  await press('Send back');
  expect(posted()).toMatchObject([{ text: '', comments: [{ line: 8, text: 'Please count the tries.' }] }]);
});

test('agents read it on request, and the page follows them', async () => {
  vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
  const working = aReading({ state: 'looking', since: new Date(Date.now() - 150_000).toISOString(), summary: '', findings: [], refuted: 0 });
  server.answers({ 'POST /shipping/review/reading': { reading: working } });
  await open();
  await press('Agent review');
  expect(server.sent('POST /shipping/review/reading')).toEqual([{ folder: '/code/tally', number: 8 }]);
  expect(said()).toBe('An agent is reviewing the changes · 2m 30s');

  // What the person writes meanwhile stays.
  await press(/^Changes/);
  await press('Comment on line 9');
  await fill(field('Comment on line 9'), 'Mine');
  await press('OK');
  await fill(field('Review text'), 'My text.');
  server.answers({ 'GET /shipping/review/reading': { reading: { ...working, state: 'checking' } } });
  vi.advanceTimersByTime(4000);
  await settle();
  expect(said()).toContain('Another agent is checking the findings');
  reading({ refuted: 0 });
  vi.advanceTimersByTime(4000);
  await settle();
  expect(said()).toBe('2 problems A job runs again after it failed.');
  expect(comments()).toEqual(['Mine a.go:9']);
  expect(textIn(field('Review text'))).toBe('My text.');
  const asked = server.calls.length;
  vi.advanceTimersByTime(8000);
  await settle();
  expect(server.calls.length).toBe(asked);
  vi.useRealTimers();
});

test('after new commits, agents can read it again, and what they find no more goes', async () => {
  reading();
  await open();
  await press('Keep', problem(ENDLESS));
  await press('Keep', problem(CALLER));
  await press(/^The caller expects/);
  await press('Edit comment', problem(CALLER));
  await fill(field('Comment on c.go:40'), 'Who calls it?');
  await press('OK');
  await press(/^Changes/);
  await press('Comment on line 2');
  await fill(field('Comment on line 2'), 'Why three?');
  await press('OK');
  server.answers({ 'GET /shipping/review': aPull({ head: 'h2', diff: DIFF.replace('retry()', 'retry(3)').replace('var n = 3', 'var m = 3') }) });
  server.answers({ 'POST /shipping/review/reading': { reading: aReading({ head: 'h2', since: '2026-12-27T11:00:00Z', findings: [], refuted: 0, summary: 'It retries three times.' }) } });
  await again();
  expect(said()).toContain('New commits since this review.');
  // The line is another one now, so what was said about it is posted with the text.
  expect((control(/^Why three/) as HTMLButtonElement).disabled).toBe(true);
  await press(/^Changes/);
  expect(changes().textContent).not.toContain('Why three?');
  await press('Comment on line 2');
  await fill(field('Comment on line 2'), 'Why m?');
  await press('OK');
  expect(comments()).toEqual(['Why three? b.go:2 · Outdated', 'Why m? b.go:2']);
  await press(/^Changes/);
  expect(changes().open).toBe(false);
  await press(/^Why m/);
  expect(changes().open).toBe(true);
  await press('Remove the comment on b.go, line 2', document.querySelector('[aria-label="Comments"] li:last-child')!);

  await press('Rerun agent review');
  expect(said()).toBe('No problems found It retries three times.');
  // What the person has changed is theirs.
  expect(comments()).toEqual(['Who calls it? c.go:40 · Outdated', 'Why three? b.go:2 · Outdated']);
  await press('Send back');
  expect(posted()).toMatchObject([{ head: 'h2', text: '`c.go:40`: Who calls it?\n\n`b.go:2`: Why three?', comments: [] }]);
});

test('a problem that agents find once more keeps its decision, on the line that it has now', async () => {
  reading();
  await open();
  await press('Keep', problem(ENDLESS));
  await press('Drop', problem(CALLER));
  // The line is the same, and its code another one.
  server.answers({ 'GET /shipping/review': aPull({ head: 'h2', diff: DIFF.replace('retry()', 'retry(3)') }) });
  reading({ head: 'h2', since: '2026-12-27T11:00:00Z' });
  await again();
  expect(problems()).toEqual([`${ENDLESS} Kept`, `${CALLER} Dropped`]);
  await press('Send back');
  expect(posted()).toMatchObject([{ head: 'h2', text: '', comments: [{ path: 'a.go', line: 8 }] }]);
});

test('agents read newer commits than the page shows', async () => {
  server.answers({ 'POST /shipping/review/reading': { reading: aReading({ head: 'h2', findings: [{ path: 'a.go', line: 8, title: 'Three are not enough', text: 'It gives up.' }] }) } });
  await open();
  server.answers({ 'GET /shipping/review': aPull({ head: 'h2', diff: DIFF.replace('retry()', 'retry(3)') }) });
  await press('Agent review');
  expect(said()).not.toContain('New commits since this review.');
  expect(wordsOf(problem('Three are not enough'))).toContain('retry(3)');
});

test.each([
  [aReading({ state: 'failed', problem: 'limit', findings: [], summary: '' }), 'The agent review failed. The agent is at its usage limit. Try again later. Rerun'],
  [aReading({ problem: 'no_agent', refuted: 0 }), '2 problems A job runs again after it failed. Not checked a second time. The model is not connected. Choose another one in Settings › Models. Rerun'],
  [aReading({ findings: [], refuted: 2 }), 'No problems found A job runs again after it failed.'],
])('how a reading ended', async (ended, want) => {
  server.answers({ 'GET /shipping/review/reading': { reading: ended } });
  await open();
  expect(said()).toBe(want);
});

test('what goes wrong is said, and nothing is lost', async () => {
  server.answers({ 'POST /shipping/review': new Refusal(409, 'GitHub rejected the review.', 'pull_review_not_posted', { output: 'Line could not be resolved' }) });
  server.answers({ 'POST /shipping/review/reading': new Refusal(429, 'GitHub takes no more requests for a while.') });
  await open();
  await press('Agent review');
  expect(alerts()).toEqual(['The agent review was not started. GitHub takes no more requests for a while.']);
  await fill(field('Review text'), 'Fine.');
  await press('Comment');
  expect(posted()).toMatchObject([{ verdict: 'comment', text: 'Fine.' }]);
  expect(alerts().at(-1)).toContain('The review was not posted. GitHub rejected the review.');
  expect(textIn(field('Review text'))).toBe('Fine.');
});

test('one of the person, and one that cannot be loaded', async () => {
  server.answers({ 'GET /shipping/review': aPull({ mine: true, text: '' }) });
  await open();
  expect(() => control('Approve')).toThrow();
  expect(() => control('Send back')).toThrow();
  expect(control('Comment')).toBeTruthy();
  server.answers({ 'GET /shipping/review': new Refusal(404, 'This pull request is not open any more.') });
  await again();
  expect(document.querySelector('h1')!.textContent).toBe('Pull request #8');
  expect(alerts()[0]).toContain('The pull request could not be loaded. This pull request is not open any more.');
});

test('a problem is shown among the changes, also where many files are a list first', async () => {
  const many = Array.from({ length: 40 }, (_, i) => DIFF.replaceAll('a.go', `a${i}.go`).replaceAll('b.go', `b${i}.go`)).join('');
  server.answers({ 'GET /shipping/review': aPull({ diff: many }) });
  reading({ findings: [{ path: 'a7.go', line: 8, title: ENDLESS, text: 'Nothing counts the tries.' }] });
  await open();
  await press(/^Changes/);
  const lines = () => [...changes().querySelectorAll('article')].filter((file) => file.querySelector('.diff-lines')).map((file) => wordsOf(control(/\.go$/, file)));
  expect(changes().querySelectorAll('article')).toHaveLength(80);
  expect(lines()).toEqual([]);
  await press('a7.go:8');
  expect(lines()).toEqual(['a7.go']);
  expect(wordsOf(changes().querySelector('.is-target')!)).toContain('retry()');
});

test('commits that are pushed while a person reads wait until they ask for them', async () => {
  openWorkspace('one', ['/code/tally']);
  const onHost = (head: string, read: number) => server.answers({ 'GET /shipping': aPage({
    repositories: [aRepository({ known_at: new Date(Date.now() + read).toISOString() })],
    others: [{ repository: 'tally', task: null, place: 0, pull: aPullIn({ head }) }],
  }) });
  // What GitHub said before the page was opened can be older than the pull request.
  onHost('h0', -60_000);
  await open();
  expect(() => control('New commits')).toThrow();
  onHost('h2', 60_000);
  document.dispatchEvent(new Event('visibilitychange'));
  await settle();
  expect(about()).toBe('Posts to GitHub · new commits');
  await press(/^Changes/);
  expect(wordsOf(changes())).toContain('retry()');
  server.answers({ 'GET /shipping/review': aPull({ head: 'h2', diff: DIFF.replace('retry()', 'retry(3)') }) });
  await press('New commits');
  expect(wordsOf(changes())).toContain('retry(3)');
  expect(() => control('New commits')).toThrow();
  expect(about()).toBe('Posts to GitHub');
});

test('a phone has the answers in the field at its foot, each with its word, and a comment in their place while it is written', async () => {
  windowIs(390);
  reading();
  await show(withFoot(ReviewPage), { pinia, at: AT });
  expect(fieldAtFoot()).toBe(field('Review text'));
  const inField = () => fieldAtFoot()!.closest('.md-field')!;
  expect(['Comment', 'Send back', 'Approve'].map((name) => (control(name, inField()) as HTMLButtonElement).disabled)).toEqual([true, true, false]);
  expect(wordsOf(inField())).toContain('2 undecided');
  expect(() => control(/^Post/)).toThrow();
  await press(/^Changes/);
  await press('a.go');
  await press('Comment on line 8');
  expect(fieldAtFoot()).toBe(field('Comment on line 8'));
  await fill(field('Comment on line 8'), 'How often?');
  await press('OK');
  expect(fieldAtFoot()).toBe(field('Review text'));
  await press('Approve');
  expect(posted()).toMatchObject([{ verdict: 'approve', comments: [{ text: 'How often?' }] }]);
});
