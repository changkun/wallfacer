// What GitHub and git would say about the repository of the demo, which has no remote.
import { TASK } from './ids.mjs';

const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
const sha = (part) => part.repeat(5);
const folder = '/tally';
const HOST = 'https://github.example/mara/tally';

const TITLE = {
  [TASK.csv]: 'Export the week as CSV',
  [TASK.running]: 'Show what is running on the page',
  [TASK.signOut]: 'Sign out and forget the token',
  [TASK.signIn]: 'Sign in with a device code',
  [TASK.links]: 'Check the links of the docs',
  [TASK.restore]: 'Say how to go back to an earlier copy',
};
const named = (id) => ({ id, title: TITLE[id] });

const checks = (counts) => ({ passed: 0, failed: 0, running: 0, no_result: 0, ...counts });
const pull = (number, over) => ({
  number, title: '', url: `${HOST}/pull/${number}`, author: 'mara', draft: false, head: sha('4be1c02d'), checks: checks({ state: 'passed', passed: 6 }), asked_by: [],
  waits_for_me: false, conflict: false, behind: false, ready: false, auto: false, queue: null, reviews: 0, tell: false, update: false, continue: false, ...over,
});
const coming = (task, over) => ({ repository: 'tally', task: task ? named(task) : null, place: 0, pull: null, ...over });
const change = (task, part, minutes, state) => ({ task: named(task), title: TITLE[task], commit: sha(part), at: ago(minutes), checks: state });

const repository = {
  folder, name: 'tally', branch: 'main', url: HOST, known_at: ago(1), checks: 'passed', failure: null,
  waiting: [
    change(TASK.signIn, '9c41d7ea', 22, 'running'), change(TASK.links, '37f0b815', 95, 'passed'),
    { task: null, title: 'Name the port in the help', commit: sha('e2086a4c'), at: ago(170), checks: 'passed' },
    change(TASK.restore, '5ad93b60', 260, 'passed'),
  ],
  waiting_tasks: 3, waiting_total: 9, by_tag: true, releasing: false, next: ['v0.4.1', 'v0.5.0', 'v1.0.0'], releasable: sha('37f0b815'), command: '',
  deployed: [
    { environment: 'preview', commit: sha('37f0b815'), at: ago(80), url: 'https://preview.tally.example', state: 'passed', waits: false },
    { environment: 'production', commit: sha('c81e5f27'), at: ago(3 * 1440), url: 'https://tally.example', state: 'passed', waits: false },
  ],
  releases: [
    { tag: 'v0.4.0', at: ago(3 * 1440), tasks: 7, url: `${HOST}/releases/v0.4.0` },
    { tag: 'v0.3.2', at: ago(12 * 1440), tasks: 2, url: `${HOST}/releases/v0.3.2` },
    { tag: 'v0.3.1', at: ago(19 * 1440), tasks: 4, url: `${HOST}/releases/v0.3.1` },
  ],
};

const page = {
  repositories: [repository],
  coming: [
    coming(TASK.running, { place: 1, step: 'check' }),
    coming(TASK.signOut, { pull: pull(41, { review: 'approved', ready: true, merge: 'now' }) }),
    coming(TASK.csv, { pull: pull(42, { checks: checks({ state: 'failed', passed: 3, failed: 1 }), review: 'changes_requested', asked_by: ['bo'], reviews: 1, tell: true }) }),
  ],
  others: [
    coming(null, { pull: pull(39, { title: 'Dark colors for the report', author: 'chen', waits_for_me: true }) }),
    coming(null, { pull: pull(36, { title: 'Update the Go toolchain', author: 'renovate', checks: checks({ state: 'running', passed: 4, running: 2 }) }) }),
  ],
  others_total: 2,
};

const failing = {
  ...page,
  repositories: [{
    ...repository, checks: 'failed', releasable: sha('37f0b815'), waiting: [change(TASK.signIn, '9c41d7ea', 22, 'failed'), ...repository.waiting.slice(1)],
    failure: { commit: sha('9c41d7ea'), subject: 'cli: sign in with a device code', since: ago(17), tasks: [named(TASK.signIn)], others: false, repair: null },
  }],
};

const check = (id, name, state, over) => ({ id, name, state, required: true, text: '', url: `${HOST}/actions/job/${id}`, started_at: ago(24), ended_at: ago(21), ...over });
const REST = {
  checks: { checks: [
    check(71, 'test', 'failed'), check(72, 'lint', 'passed'), check(73, 'build', 'passed'),
    check(0, 'preview', 'passed', { required: false, text: 'Ready', started_at: undefined, ended_at: undefined }),
  ] },
  'checks/71/log': { log: '=== RUN   TestExport\n    export_test.go:41: the week begins on Sunday, want Monday\n--- FAIL: TestExport (0.02s)\nFAIL\nFAIL\ttally/internal/report\t0.214s' },
  reviews: {
    reviews: [{
      id: 'r1', author: 'bo', known: true, changes: true, approves: false, text: 'Reads well. One thing about the weeks before this can go in.', url: `${HOST}/pull/42#r1`, at: ago(31),
      comments: [{ thread: 't1', resolved: false, path: 'internal/report/export.go', line: 28, text: 'We need **ISO weeks** here: they begin on Monday.', url: `${HOST}/pull/42#c1` }],
    }],
    told: [],
  },
  runs: { runs: [{ name: 'release', state: 'passed', url: `${HOST}/actions/runs/9`, at: ago(3 * 1440) }] },
  proposals: { proposals: [{ folder: '', name: '', shipping: { land: 'pull', check: 'make check', release: 'tag', command: '' }, reasons: ['pull_only', 'tags'] }] },
};

/** Has the server answer with a repository on GitHub. */
const ships = (said, rest) => async (browserPage) => {
  await browserPage.route('**/api/**/shipping', (route) => route.fulfill({ json: said }));
  for (const [address, json] of Object.entries(rest)) await browserPage.route(new RegExp(`/shipping/${address}(\\?|$)`), (route) => route.fulfill({ json }));
};
const { proposals, ...asked } = REST;
export const onItsWay = ships(page, { ...asked, proposals: { proposals: [] } });
/** Nobody has said how the workspace ships, and the repository says what fits. */
export const undecided = ships(page, { ...asked, proposals: { ...proposals, undecided: true } });
export const mainFails = ships(failing, { ...asked, proposals });
