// What GitHub and git would say about the repository of the demo, which has no remote.
import { REPOSITORY as HOST, TASK } from './ids.mjs';

const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
const sha = (part) => part.repeat(5);
const folder = '/agentlog';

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
  number, title: '', url: `${HOST}/pull/${number}`, author: 'changkun', draft: false, head: sha('4be1c02d'), checks: checks({ state: 'passed', passed: 6 }), asked_by: [],
  waits_for_me: false, conflict: false, behind: false, ready: false, auto: false, queue: null, reviews: 0, comments: 0, tell: false, update: false, continue: false, ...over,
});
const coming = (task, over) => ({ repository: 'agentlog', task: task ? named(task) : null, place: 0, pull: null, waits: false, ...over });
const entry = (over) => ({ task: '', title: '', by: 'Changkun Ou', tested: 'by an agent, `make check`', reviewed: '', looked_at: '', except: [], ...over });
const change = (task, part, minutes, state, over) => ({
  task: task ? named(task) : null, title: TITLE[task] ?? '', commit: sha(part), came_with: sha(part), at: ago(minutes), checks: state, author: 'Changkun Ou', commits: 1, pull: 0, kind: '', breaking: false,
  entries: task ? [entry({ task: task.slice(0, 8), title: TITLE[task] })] : [], ...over,
});
/** One that somebody has made by hand, so that nothing is recorded of it. */
const commit = (part, minutes, subject, over) => {
  const [, kind, says] = subject.match(/^(\w+)[^:]*: (.+)$/);
  return change(null, part, minutes, 'passed', { title: says[0].toUpperCase() + says.slice(1), kind, ...over });
};

const DAY = 1440;
const KINDS = ['feat', 'fix', 'docs', 'test', ''];
const kinds = (...counts) => counts.map((commits, i) => ({ name: KINDS[i], commits })).filter((k) => k.commits);

const accepted = (task, over) => [entry({ task: task.slice(0, 8), title: TITLE[task], ...over })];
const waiting = [
  change(TASK.signIn, '9c41d7ea', 22, 'running', { commits: 4, kind: 'feat', pull: 38, entries: accepted(TASK.signIn, { reviewed: 'by agents, no findings' }) }),
  change(TASK.links, '37f0b815', 95, 'passed', { kind: 'docs', author: 'Bo Chen', pull: 37, entries: accepted(TASK.links, { by: 'automation' }) }),
  commit('e2086a4c', 170, 'fix(cli): name the port in the help'),
  change(TASK.restore, '5ad93b60', 260, 'passed', { commits: 2, kind: 'docs', entries: accepted(TASK.restore, { by: 'Bo Chen', tested: '' }) }),
  commit('b18c02d7', 340, 'test: the week begins on Monday in every zone', { author: 'Bo Chen' }), commit('77ae41f0', 1500, 'feat(report): add up a month as a week, with one line for each week and the sum below'),
  commit('0d9e63b2', 1620, 'fix: an entry that runs past midnight belongs to both days', { checks: 'failed' }), commit('c4417a9e', 1700, 'chore: update the Go toolchain', { author: 'renovate' }),
  commit('19fb5d08', 3010, 'feat: take the project from the folder'), commit('ab30e7c1', 3090, 'docs: how to go back to an earlier copy', { author: 'Bo Chen' }),
];
/** What a release of the newest commit that has passed begins with. */
const NOTES = waiting.slice(1).filter((c) => c.task || ['feat', 'fix'].includes(c.kind)).map((c) => `- ${c.title}`).join('\n');
const commitsOf = (changes) => changes.reduce((n, c) => n + c.commits, 0);
/** What waits in a repository, with the number of commits that it is. */
const waits = (changes) => ({ waiting: changes, waiting_next: '', waiting_total: commitsOf(changes) });
/** What came with v0.4.0. */
const out = [
  change(TASK.csv, 'c81e5f27', 14 * DAY + 90, undefined, { title: 'A page with the hours of this week', task: { id: TASK.csv, title: 'A page with the hours of this week' }, commits: 6, kind: 'feat', pull: 31, entries: [entry({ by: 'Bo Chen', reviewed: 'by agents, 1 finding' })] }),
  commit('d01b7e55', 15 * DAY, 'fix: a running entry survives a restart', { checks: undefined, entries: [entry({ except: ['pushed (the site was down)'] })] }),
  commit('aa94c3e8', 24 * DAY, 'fix: round the hours to a quarter', { checks: undefined, author: 'Bo Chen', entries: [entry()] }),
];

const repository = {
  folder, name: 'agentlog', branch: 'main', url: HOST, known_at: ago(1), checks: 'passed', failure: null, failed_release: null,
  ...waits(waiting), by_tag: true, releasing: false, next: ['v0.4.1', 'v0.5.0', 'v1.0.0'], releasable: sha('37f0b815'), command: '',
  deployed: [
    { environment: 'preview', commit: sha('37f0b815'), at: ago(80), url: 'https://preview.agentlog.latere.example', state: 'passed', waits: false },
    { environment: 'production', commit: sha('c81e5f27'), at: ago(14 * DAY), url: 'https://agentlog.latere.example', state: 'passed', waits: false },
  ],
  releases: [
    { tag: 'v0.4.0', at: ago(14 * DAY), tasks: 7, url: `${HOST}/releases/tag/v0.4.0`, commits: 96, kinds: kinds(41, 30, 12, 9, 4) },
    { tag: 'v0.3.2', at: ago(23 * DAY), tasks: 2, url: '', commits: 11, kinds: kinds(0, 9, 2) },
    { tag: 'v0.3.1', at: ago(30 * DAY), tasks: 4, url: '', commits: 38, kinds: kinds(8, 22, 5, 0, 3) },
    { tag: 'v0.3.0', at: ago(52 * DAY), tasks: 9, url: '', commits: 121, kinds: kinds(70, 24, 11, 10, 6) },
    { tag: 'v0.2.0', at: ago(96 * DAY), tasks: 5, url: '', commits: 64, kinds: kinds(39, 12, 9, 4) },
  ],
  releases_total: 7,
};
const EARLIER = [
  { tag: 'v0.1.1', at: ago(120 * DAY), tasks: 3, url: '', commits: 22, kinds: kinds(4, 14, 4) },
  { tag: 'v0.1.0', at: ago(140 * DAY), tasks: 0, url: '', commits: 57, kinds: kinds(40, 9, 8) },
];

/** Two that wait for the person. */
export const READY = coming(TASK.signOut, { pull: pull(41, { review: 'approved', ready: true, merge: 'now' }), waits: true });
export const REVIEWED = coming(null, { pull: pull(39, { title: 'Dark colors for the report', author: 'chen', waits_for_me: true }), waits: true });

const page = {
  repositories: [repository],
  coming: [
    coming(TASK.running, { place: 1, step: 'check' }),
    READY,
    coming(TASK.csv, { pull: pull(42, { checks: checks({ state: 'failed', passed: 3, failed: 1 }), review: 'changes_requested', asked_by: ['bo'], reviews: 1, comments: 1, tell: true }), waits: true }),
  ],
  others: [
    REVIEWED,
    coming(null, { pull: pull(36, { title: 'Update the Go toolchain', author: 'renovate', checks: checks({ state: 'running', passed: 4, running: 2 }) }) }),
  ],
  others_total: 2,
};

const failing = {
  ...page,
  repositories: [{
    ...repository, checks: 'failed', ...waits([{ ...waiting[0], checks: 'failed' }, ...waiting.slice(1)]),
    failure: { commit: sha('9c41d7ea'), subject: 'cli: sign in with a device code', since: ago(17), tasks: [named(TASK.signIn)], others: false, repair: null, waits: true },
  }],
};

/** Everything is out, by a push and without GitHub. */
const released = {
  ...page, coming: [], others: [], others_total: 0,
  repositories: [{ ...repository, url: '', known_at: null, checks: undefined, ...waits([]), releasable: '', deployed: [] }],
};

/** A workspace of four repositories, of which one fails and one makes no releases. */
const several = {
  ...page, coming: page.coming.slice(1), others: page.others.slice(1), others_total: 71,
  repositories: [
    repository,
    { ...repository, folder: '/agentlog-sync', name: 'agentlog-sync', checks: 'running', ...waits(waiting.slice(4, 8)), releasable: sha('b18c02d7'), deployed: [], releases: repository.releases.slice(1, 4), releases_total: 3 },
    { ...repository, folder: '/website', name: 'website', by_tag: false, releases: [], releases_total: 0, releasable: '', next: [], ...waits(waiting.slice(8)), deployed: repository.deployed.slice(1) },
    { ...repository, folder: '/homebrew-tap', name: 'homebrew-tap', url: '', known_at: null, checks: undefined, ...waits([]), releasable: '', deployed: [] },
  ],
};

const notConnected = {
  ...page, coming: [], others: [], others_total: 0,
  repositories: [{ ...repository, known_at: null, problem: 'not_connected', checks: undefined, deployed: [], ...waits(waiting.map((c) => ({ ...c, checks: undefined }))) }],
};

const check = (id, name, state, over) => ({ id, name, state, required: true, text: '', url: `${HOST}/actions/job/${id}`, started_at: ago(24), ended_at: ago(21), ...over });
/** What has run on this computer after the last release. */
const aHook = (name, outcome) => ({ id: name, name, kind: 'command', moment: 'released', of: name, folder, trees: {}, started: ago(14 * DAY), ended: ago(14 * DAY), outcome, version: 'v0.4.0' });
const REST = {
  checks: { checks: [
    check(71, 'test', 'failed'), check(72, 'lint', 'passed'), check(73, 'build', 'passed'),
    check(0, 'preview', 'passed', { required: false, text: 'Ready', started_at: undefined, ended_at: undefined }),
  ] },
  'checks/71/log': { log: '=== RUN   TestExport\n    export_test.go:41: the week begins on Sunday, want Monday\n--- FAIL: TestExport (0.02s)\nFAIL\nFAIL\tagentlog/internal/report\t0.214s' },
  reviews: {
    reviews: [{
      id: 'r1', author: 'bo', known: true, changes: true, approves: false, text: 'Reads well. One thing about the weeks before this can go in.', url: `${HOST}/pull/42#r1`, at: ago(31),
      comments: [
        {
          thread: 't1', resolved: false, path: 'internal/report/csv.go', line: 18, removed: false, code: '\tfrom := WeekStart(now)', text: 'We need **ISO weeks** here: they begin on Monday.', url: `${HOST}/pull/42#c1`,
          replies: [{ author: 'chen', text: 'The page of the week needs the same, so both should ask `WeekStart`.', url: `${HOST}/pull/42#c2`, at: ago(22) }],
        },
        { thread: 't2', resolved: true, path: 'internal/report/csv.go', line: 22, removed: false, code: "\t\t\thours := strconv.FormatFloat(row.Total.Hours(), 'f', 2, 64)", text: 'Two decimals are enough.', url: `${HOST}/pull/42#c3`, replies: [] },
      ],
    }],
    comments: [{ author: 'chen', text: 'I want this for my invoices. Can it also export the week before?', url: `${HOST}/pull/42#c4`, at: ago(18) }],
    told: [],
  },
  runs: { runs: [{ name: 'release', state: 'passed', url: `${HOST}/actions/runs/9`, at: ago(14 * DAY) }] },
  hooks: { runs: [aHook('npm publish', 'passed'), aHook('make announce', 'failed')] },
  releases: { releases: EARLIER },
  release: { version: 'v0.5.0', notes: NOTES },
  proposals: { proposals: [{ folder: '', name: '', shipping: { land: 'pull', release: 'tag', command: '' }, reasons: ['pull_only', 'tags'] }] },
};

const LACKS = {
  automation: (c) => c.entries.some((e) => e.by === 'automation'), untested: (c) => c.entries.some((e) => !e.tested),
  except: (c) => c.entries.some((e) => e.except.length), unsaid: (c) => !c.entries.length,
};
/** What the server says to ?release= and ?only=. */
function changesAt(address) {
  const { release, only } = Object.fromEntries(new URL(address).searchParams);
  const changes = { '': waiting, 'v0.4.0': out.slice(0, 2), 'v0.3.2': out.slice(2) }[release] ?? [];
  return { changes: only ? changes.filter(LACKS[only]) : changes, next: '' };
}

/** Has the server answer with a repository on GitHub. */
const ships = (said, rest) => async (browserPage) => {
  await browserPage.route('**/api/**/shipping', (route) => route.fulfill({ json: said }));
  await browserPage.route(/\/shipping\/changes\?/, (route) => route.fulfill({ json: changesAt(route.request().url()) }));
  for (const [address, json] of Object.entries(rest)) await browserPage.route(new RegExp(`/shipping/${address}(\\?|$)`), (route) => route.fulfill({ json }));
};
const { proposals, ...asked } = REST;
/** What others wrote on GitHub about the pull request of a task. */
const talk = (json) => (browserPage) => browserPage.route(/\/shipping\/reviews\?/, (route) => route.fulfill({ json }));
export const isTalkedAbout = talk(REST.reviews);
/** Nobody has written anything about it. */
export const isAlone = talk({ reviews: [], comments: [], told: [] });
export const onItsWay = ships(page, { ...asked, proposals: { proposals: [] } });
/** The hooks for after a release are in the repository, and nobody has allowed them. */
export const releaseHeld = async (browserPage) => {
  await onItsWay(browserPage);
  await browserPage.route('**/shipping/release', (route) => route.fulfill({ status: 409, json: { error: { code: 'hooks_not_allowed', message: 'The hooks of this repository are not allowed yet.' } } }));
};
/** What it has on its way, for a repository that has never made a release. */
export const neverReleased = ships(
  { ...page, repositories: [{ ...repository, by_tag: false, releases: [], releases_total: 0, releasable: '', deployed: [], next: [] }] }, { ...asked, proposals: { proposals: [] } },
);
/** It has versions, and nobody has chosen how it makes the next one. */
export const notSetUp = ships(
  { ...page, coming: [], others: [], others_total: 0, repositories: [{ ...repository, by_tag: false, releasable: '', next: [] }] }, { ...asked, proposals: { proposals: [] } },
);
/** Nobody has said how the workspace ships, and the repository says what fits. */
export const undecided = ships({ ...page, repositories: [{ ...repository, by_tag: false, releasable: '', next: [] }] }, { ...asked, proposals: { ...proposals, undecided: true } });
export const mainFails = ships(failing, { ...asked, proposals: { proposals: [] } });
/** The release of this night was not made. */
export const releaseFailed = ships({ ...page, repositories: [{ ...repository, failed_release: {
  commit: sha('37f0b815'), version: 'v0.5.0', at: ago(410), reason: 'The tag could not be pushed: GitHub allows only maintainers to create tags that begin with v.',
} }] }, { ...asked, proposals: { proposals: [] } });
export const allReleased = ships(released, { ...asked, proposals: { proposals: [] } });
export const fourRepositories = ships(several, { ...asked, proposals });
export const withoutGitHub = ships(notConnected, { ...asked, proposals: { proposals: [] } });
