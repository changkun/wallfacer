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
const change = (task, part, minutes, state, over) => ({ task: task ? named(task) : null, title: TITLE[task] ?? '', commit: sha(part), at: ago(minutes), checks: state, author: 'Mara Lind', commits: 1, kind: '', ...over });
const commit = (part, minutes, title, over) => change(null, part, minutes, 'passed', { title, kind: title.split(/[(:]/)[0], ...over });

const DAY = 1440;
// The commits of each day since the release, by kind: feat, fix, docs, test and the rest.
const DAYS = [[2, 0, 1, 0, 0], [5, 2, 0, 1, 1], [3, 4, 1, 0, 0], [0, 1, 0, 0, 0], [0, 0, 2, 0, 0], [6, 3, 0, 2, 1], [9, 4, 1, 3, 0], [7, 2, 3, 1, 1], [4, 6, 0, 2, 2], [11, 3, 2, 4, 1], [1, 2, 0, 0, 0], [0, 1, 1, 0, 0], [8, 5, 2, 1, 0], [12, 4, 1, 3, 2], [6, 2, 1, 1, 0]];
const KINDS = ['feat', 'fix', 'docs', 'test', ''];
const kinds = (...counts) => counts.map((commits, i) => ({ name: KINDS[i], commits })).filter((k) => k.commits);
const course = (days) => ({
  bars: days.map((commits, i) => ({ at: new Date(new Date().setHours(0, 0, 0, 0) - (days.length - 1 - i) * DAY * 60_000).toISOString(), commits })),
  kinds: KINDS.map((name, i) => ({ name, commits: days.reduce((n, d) => n + d[i], 0) })),
});
const total = (days) => days.flat().reduce((n, c) => n + c, 0);

const waiting = [
  change(TASK.signIn, '9c41d7ea', 22, 'running', { commits: 4, kind: 'feat' }), change(TASK.links, '37f0b815', 95, 'passed', { kind: 'docs', author: 'Bo Chen' }),
  commit('e2086a4c', 170, 'fix(cli): name the port in the help'), change(TASK.restore, '5ad93b60', 260, 'passed', { commits: 2, kind: 'docs' }),
  commit('b18c02d7', 340, 'test: the week begins on Monday in every zone', { author: 'Bo Chen' }), commit('77ae41f0', 1500, 'feat(report): add up a month as a week, with one line for each week and the sum below'),
  commit('0d9e63b2', 1620, 'fix: an entry that runs past midnight belongs to both days', { checks: 'failed' }), commit('c4417a9e', 1700, 'chore: update the Go toolchain', { author: 'renovate' }),
  commit('19fb5d08', 3010, 'feat: remember the last project'), commit('ab30e7c1', 3090, 'docs: how to go back to an earlier copy', { author: 'Bo Chen' }),
];
const repository = {
  folder, name: 'tally', branch: 'main', url: HOST, known_at: ago(1), checks: 'passed', failure: null, failed_release: null,
  waiting, waiting_tasks: 3, waiting_total: total(DAYS), course: course(DAYS), by_tag: true, releasing: false, next: ['v0.4.1', 'v0.5.0', 'v1.0.0'], releasable: sha('37f0b815'), command: '',
  deployed: [
    { environment: 'preview', commit: sha('37f0b815'), at: ago(80), url: 'https://preview.tally.example', state: 'passed', waits: false },
    { environment: 'production', commit: sha('c81e5f27'), at: ago(14 * DAY), url: 'https://tally.example', state: 'passed', waits: false },
  ],
  releases: [
    { tag: 'v0.4.0', at: ago(14 * DAY), tasks: 7, url: `${HOST}/releases/v0.4.0`, commits: 96, kinds: kinds(41, 30, 12, 9, 4) },
    { tag: 'v0.3.2', at: ago(23 * DAY), tasks: 2, url: '', commits: 11, kinds: kinds(0, 9, 2) },
    { tag: 'v0.3.1', at: ago(30 * DAY), tasks: 4, url: '', commits: 38, kinds: kinds(8, 22, 5, 0, 3) },
    { tag: 'v0.3.0', at: ago(52 * DAY), tasks: 9, url: '', commits: 121, kinds: kinds(70, 24, 11, 10, 6) },
    { tag: 'v0.2.0', at: ago(96 * DAY), tasks: 5, url: '', commits: 64, kinds: kinds(39, 12, 9, 4) },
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

/** Everything is out, by a push and without GitHub. */
const released = {
  ...page, coming: [], others: [], others_total: 0,
  repositories: [{ ...repository, url: '', known_at: null, checks: undefined, waiting: [], waiting_tasks: 0, waiting_total: 0, course: course(DAYS.map((d) => d.map(() => 0))), deployed: [] }],
};

const QUIET = [[0, 1, 0, 0, 0], [0, 0, 0, 0, 0], [1, 2, 0, 0, 0], [0, 0, 1, 0, 0], [2, 0, 0, 0, 0], [0, 1, 0, 0, 0]];
/** A workspace of four repositories, of which one fails and one makes no releases. */
const several = {
  ...page, coming: page.coming.slice(1), others: page.others.slice(1), others_total: 71,
  repositories: [
    repository,
    { ...repository, folder: '/tally-sync', name: 'tally-sync', checks: 'running', waiting: waiting.slice(4, 8), waiting_tasks: 0, waiting_total: total(QUIET), course: course(QUIET), deployed: [], releases: repository.releases.slice(1, 4) },
    { ...repository, folder: '/website', name: 'website', by_tag: false, releases: [], waiting: waiting.slice(8), waiting_tasks: 0, waiting_total: 912, course: course(QUIET), deployed: repository.deployed.slice(1) },
    { ...repository, folder: '/homebrew-tap', name: 'homebrew-tap', url: '', known_at: null, checks: undefined, waiting: [], waiting_tasks: 0, waiting_total: 0, deployed: [] },
  ],
};

const notConnected = {
  ...page, coming: [], others: [], others_total: 0,
  repositories: [{ ...repository, known_at: null, problem: 'not_connected', checks: undefined, deployed: [], waiting: waiting.map((c) => ({ ...c, checks: undefined })) }],
};

const entry = (over) => ({ task: '', title: '', by: 'Mara Lind', tested: '', reviewed: '', looked_at: '', except: [], ...over });
const accepted = (part, title, minutes, release, entries, over) => ({ commit: sha(part), title, author: 'Mara Lind', at: ago(minutes), commits: 1, pull: 0, release, entries, ...over });
const record = [
  accepted('9c41d7ea', 'cli: sign in with a device code', 22, '', [entry({ tested: 'by an agent, `make check`', reviewed: 'by agents, no findings' })], { commits: 4, pull: 38 }),
  accepted('37f0b815', 'docs: check the links', 95, '', [entry({ by: 'automation', tested: '`make check`' })], { author: 'Bo Chen', pull: 37 }),
  accepted('e2086a4c', 'fix(cli): name the port in the help', 170, '', []),
  accepted('5ad93b60', 'docs: how to go back to an earlier copy', 260, '', [entry({ by: 'Bo Chen', tested: 'by an agent', reviewed: 'by agents, 2 findings' })]),
  accepted('77ae41f0', 'feat(report): add up a month as a week', 1500, '', [entry({ tested: 'by an agent', except: ['pushed (the site was down)'] })]),
  accepted('c81e5f27', 'feat(web): a page with the hours of this week', 14 * DAY + 90, 'v0.4.0', [entry({ by: 'Bo Chen', tested: '`make check`', reviewed: 'by agents, 1 finding' })], { commits: 6, pull: 31 }),
  accepted('d01b7e55', 'fix: a running entry survives a restart', 15 * DAY, 'v0.4.0', [entry({ tested: '`make check`' })]),
  accepted('aa94c3e8', 'fix: round the hours to a quarter', 24 * DAY, 'v0.3.2', [entry({ tested: 'by an agent' })], { author: 'Bo Chen' }),
];

const check = (id, name, state, over) => ({ id, name, state, required: true, text: '', url: `${HOST}/actions/job/${id}`, started_at: ago(24), ended_at: ago(21), ...over });
/** What has run on this computer after the last release. */
const aHook = (name, outcome) => ({ id: name, name, kind: 'command', moment: 'released', of: name, folder, trees: {}, started: ago(14 * DAY), ended: ago(14 * DAY), outcome, version: 'v0.4.0' });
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
  runs: { runs: [{ name: 'release', state: 'passed', url: `${HOST}/actions/runs/9`, at: ago(14 * DAY) }] },
  hooks: { runs: [aHook('npm publish', 'passed'), aHook('make announce', 'failed')] },
  record: { changes: record, next: '' },
  changes: { changes: waiting.slice(5).map((c, i) => ({ ...c, checks: undefined, at: ago((14 + i) * DAY + 60) })), next: 0 },
  proposals: { proposals: [{ folder: '', name: '', shipping: { land: 'pull', release: 'tag', command: '' }, reasons: ['pull_only', 'tags'] }] },
};

/** Has the server answer with a repository on GitHub. */
const ships = (said, rest) => async (browserPage) => {
  await browserPage.route('**/api/**/shipping', (route) => route.fulfill({ json: said }));
  for (const [address, json] of Object.entries(rest)) await browserPage.route(new RegExp(`/shipping/${address}(\\?|$)`), (route) => route.fulfill({ json }));
};
const { proposals, ...asked } = REST;
export const onItsWay = ships(page, { ...asked, proposals: { proposals: [] } });
/** The hooks for after a release are in the repository, and nobody has allowed them. */
export const releaseHeld = async (browserPage) => {
  await onItsWay(browserPage);
  await browserPage.route('**/shipping/release', (route) => route.fulfill({ status: 409, json: { error: { code: 'hooks_not_allowed', message: 'The hooks of this repository are not allowed yet.' } } }));
};
/** What it has on its way, for a repository that has never made a release. */
export const neverReleased = ships(
  { ...page, repositories: [{ ...repository, by_tag: false, releases: [], deployed: [], next: [] }] },
  { ...asked, record: { changes: record.map((c) => ({ ...c, release: '' })), next: '' }, proposals: { proposals: [] } },
);
/** Nobody has said how the workspace ships, and the repository says what fits. */
export const undecided = ships(page, { ...asked, proposals: { ...proposals, undecided: true } });
export const mainFails = ships(failing, { ...asked, proposals: { proposals: [] } });
export const allReleased = ships(released, { ...asked, proposals: { proposals: [] } });
export const fourRepositories = ships(several, { ...asked, proposals });
export const withoutGitHub = ships(notConnected, { ...asked, proposals: { proposals: [] } });
