import { expect, test } from 'vitest';
import type { ShippedChange } from '../api/types.gen';
import { alerts, control, press, Refusal, serve, settle, show, stores, together, wordsOf, type Answer } from '../../tests/page';
import { aPage, aRepository, commit, minutesAgo, openShipping } from '../../tests/shipping';
import CommitPage from './CommitPage.vue';

const PATCH = ['diff --git a/a.go b/a.go', '--- a/a.go', '+++ b/a.go', '@@ -7,2 +7,3 @@', ' func run() {', '-\tonce()', '+\tretry()', '+\twait()', ''].join('\n');
const TASK = '5b1c9a52-0000-4000-8000-000000000000';
const aChange = (over: Partial<ShippedChange> = {}): ShippedChange => ({
  commit: commit(3), came_with: commit(3), title: 'Retry in the queue', author: 'Kim Lee', at: minutesAgo(60), commits: 2, pull: 0, kind: '', breaking: false, release: 'v0.7.0', text: 'It waits **between** the tries.', patch: PATCH, cut: false,
  entries: [{ task: '5b1c9a52', title: 'Retries', by: 'Anna Berg', tested: 'by an agent, `make check`', reviewed: 'by agents, 2 findings', looked_at: 'a.sql', except: ['not by a pull request (the site was down)'] }],
  tasks: [{ id: TASK, title: 'Retries' }], ...over,
});
const answers = (change: Answer<'GET /shipping/commit'> = aChange(), page = aPage()) => together({
  'GET /shipping': page, 'GET /shipping/commit': change, 'GET /shipping/checks': { checks: [{ id: 41, name: 'lint', state: 'passed', required: false, text: '', url: '' }] },
});
async function open(...of: Parameters<typeof answers>) {
  const pinia = stores();
  const server = serve(answers(...of));
  const { router } = await show(CommitPage, { pinia, at: `/shipping/commit?folder=/code/tally&commit=${commit(3)}` });
  return { server, router };
}
const part = (name: string) => document.querySelector(`section[aria-label="${name}"]`);

test('a press anywhere on a commit opens what it changes', async () => {
  const { router } = await openShipping(aPage(), answers());
  const row = [...document.querySelectorAll<HTMLElement>('li')].find((li) => wordsOf(li).includes('fix a typo'))!;
  row.click();
  await settle();
  expect(router.currentRoute.value.fullPath).toBe(`/shipping/commit?folder=/code/tally&commit=${commit(2)}`);
});

test('the page of a commit has its task, its files, who accepted it and its checks', async () => {
  const { server } = await open();
  expect(document.querySelector('h1')!.textContent).toBe('Retry in the queue');
  expect(server.calls.find((c) => c.call === 'GET /shipping/commit')!.query).toEqual({ folder: '/code/tally', commit: commit(3) });
  expect(document.body.textContent).toContain('Kim Lee, 1h ago · v0.7.0 · 2 commits');
  expect(document.querySelector('strong')!.textContent).toBe('between');
  expect(wordsOf(document.querySelector('.diff-file')!)).toContain('retry()');
  expect(control('Open file').getAttribute('href')).toBe('/files?file=/code/tally/a.go');
  expect([...part('Record')!.querySelectorAll('dl > *')].map(wordsOf)).toEqual([
    'Approved', 'by Anna Berg', 'Tested', 'by an agent, make check', 'Reviewed', 'by agents, 2 findings',
    'Files reviewed', 'a.sql', 'Exception', 'not by a pull request (the site was down)',
  ]);
  expect(control('Retries').getAttribute('href')).toBe(`/board?task=${TASK}`);
  // The task and the files come first, and the words of the commit and its record after them.
  const inOrder = [control('Retries'), document.querySelector('.diff-file')!, document.querySelector('strong')!, part('Record')!];
  for (const [i, one] of inOrder.slice(1).entries()) expect(inOrder[i].compareDocumentPosition(one) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(wordsOf(part('Checks')!)).toContain('lint');
  expect(control('33333333 on GitHub').getAttribute('href')).toBe(`https://github.example/octo/tally/commit/${commit(3)}`);
});

test('the task whose name the page has is a button', async () => {
  await open(aChange({ title: 'Retries' }));
  expect(control('Task').getAttribute('href')).toBe(`/board?task=${TASK}`);
  expect(() => control('Retries')).toThrow();
});

test('several files are a list with the size of each, and a press opens one', async () => {
  await open(aChange({ patch: PATCH + PATCH.replaceAll('a.go', 'b.go').replace('-\tonce()\n', '') }));
  expect(document.body.textContent).toContain('2 commits · 2 files');
  expect(document.body.textContent).not.toContain('retry()');
  expect([...document.querySelectorAll('.diff-file')].map(wordsOf)).toEqual(['a.go+2−1', 'b.go+2']);
  await press('b.go');
  const [first, second] = document.querySelectorAll('.diff-file');
  expect([wordsOf(first).includes('retry()'), wordsOf(second).includes('retry()')]).toEqual([false, true]);
});

const newFile = (path: string, ...lines: string[]) => [`diff --git a/${path} b/${path}`, 'new file mode 100644', '--- /dev/null', `+++ b/${path}`, `@@ -0,0 +1,${lines.length} @@`, ...lines.map((l) => `+${l}`), ''].join('\n');

test('a new Markdown file is shown as it reads, and what it links to opens', async () => {
  const { router } = await open(aChange({ patch: newFile('docs/queue.md', 'It has **limits**, see [the code](../a.go).', '', '# Tries'), text: '' }));
  const file = document.querySelector('.diff-file')!;
  expect(file.querySelector('h1')!.textContent).toBe('Tries');
  expect(file.querySelector('strong')!.textContent).toBe('limits');
  expect(file.textContent).not.toContain('**');
  await press('the code', file);
  expect(router.currentRoute.value.fullPath).toBe('/files?file=/code/tally/a.go');
});

test('a new Markdown file whose end is missing, and one that was changed, have their lines', async () => {
  await open(aChange({ patch: newFile('docs/queue.md', '# The queue'), cut: true }));
  expect(wordsOf(document.querySelector('.diff-lines')!)).toBe('1# The queue');
  await open(aChange({ patch: PATCH.replaceAll('a.go', 'a.md') }));
  expect(wordsOf([...document.querySelectorAll('.diff-lines')].at(-1)!)).toContain('retry()');
});

test('a task that is not here any more has its name, and the record names each of several', async () => {
  const other = { task: '77aa0011', title: 'Shorter waits', by: 'Kim Lee', tested: '', reviewed: '', looked_at: '', except: [] };
  await open(aChange({ entries: [...aChange().entries, other] }));
  const tasks = document.querySelector('ul[aria-label="Tasks"]')!;
  expect([...tasks.querySelectorAll('li')].map(wordsOf)).toEqual(['Retries', 'Shorter waits']);
  expect([...tasks.querySelectorAll('a')].map(wordsOf)).toEqual(['Retries']);
  expect([...part('Record')!.querySelectorAll('dl')].map((dl) => wordsOf(dl.querySelector('dd')!))).toEqual(['Retries', 'Shorter waits']);
});

test('a file that the commit deleted cannot be opened', async () => {
  await open(aChange({ patch: PATCH.replace('--- a/a.go', 'deleted file mode 100644\n--- a/a.go').replace('+++ b/a.go', '+++ /dev/null') }));
  expect(document.body.textContent).toContain('Deleted');
  expect(document.querySelector('[aria-label="Open file"]')).toBeNull();
});

test('a commit without a record, a host or a file says no more than it has', async () => {
  await open(aChange({ entries: [], tasks: [], text: '', patch: '', release: '', commits: 1 }), aPage({ repositories: [aRepository({ url: '', known_at: null })] }));
  expect([part('Record'), part('Checks')]).toEqual([null, null]);
  expect(document.body.textContent).toContain('No files changed.');
  expect(document.body.textContent).not.toContain('on GitHub');
});

test('the task is named where nothing is recorded, and a long change says that it is cut', async () => {
  await open(aChange({ entries: [], cut: true }));
  expect(control('Retries').getAttribute('href')).toBe(`/board?task=${TASK}`);
  expect(part('Record')).toBeNull();
  expect(document.body.textContent).toContain('The rest is too large to show.');
});

test('a commit that is not there can be asked for again', async () => {
  let there = false;
  await open(() => (there ? aChange() : new Refusal(404, 'This repository does not have the commit.', 'commit_not_found')));
  expect(alerts().join()).toContain('This repository does not have the commit.');
  there = true;
  await press('Retry');
  expect(document.querySelector('.diff-file')).not.toBeNull();
});
