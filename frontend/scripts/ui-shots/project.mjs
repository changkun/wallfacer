// The page of a project, whose work is as far as it is on an ordinary day: one task to merge, one with a
// question, two at work, one that comes later, a routine, and what has landed since the last release.
import { withEvents } from './projects.mjs';

const id = (n) => `e${String(n).padStart(7, '0')}-0000-4000-8000-000000000000`;
const MONTH = 'p1';
const CHAT = id(90);
const FOLDER = '/agentlog';
const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
/** Yesterday, whatever the time is now. */
const yesterday = (hour) => new Date(new Date(Date.now() - 86_400_000).setHours(hour, 12, 0, 0)).toISOString();
const firstOfMonth = () => { const now = new Date(); return new Date(now.getFullYear(), now.getMonth() + 1, 1, 9).toISOString(); };

const PROJECTS = [
  { id: '', name: 'General', goal: '' },
  { id: MONTH, name: 'Monthly report', goal: 'Finance gets the hours of all agents as one file for each month, on the first day of the next one.' },
  { id: 'p2', name: 'Sign-in', goal: '' }, { id: 'p3', name: 'Web page', goal: '' },
];

const task = (n, title, status, over = {}) => ({
  execution_attempt: 1, id: id(n), title, prompt: title, status, project: MONTH, session_id: 's', result: null, stop_reason: null, turns: 1, position: n,
  usage: { input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 0 }, created_at: ago(3000 - n), updated_at: ago(n), started_at: ago(n), ...over,
});
const waits = { session_id: null, turns: 0 };
const lands = (at) => ({ merges: [{ at, commits: { [FOLDER]: 'c0ffee' } }], commit_hashes: { [FOLDER]: 'c0ffee' }, updated_at: at });
const TASKS = [
  task(1, 'Export the week as CSV', 'waiting', { worktree_paths: { [FOLDER]: '/w' }, evidence: { shown: 3, not_checked: 0 }, updated_at: ago(12), result: 'The week is exported.', stop_reason: 'end_turn' }),
  task(2, 'Round to the quarter of an hour', 'waiting', { updated_at: ago(40), result: 'Also the entries that are there already?', stop_reason: 'question' }),
  task(4, 'Add up the hours by tag', 'in_progress', { steps: [{ name: 'Tests', started: ago(4) }] }),
  task(5, 'Name the file after the team', 'waiting', { parts: { all: 3, done: 2, going: 1 } }),
  task(6, 'Report of the month', 'backlog', { ...waits, depends_on: [id(1)] }),
  task(7, 'Monthly file', 'backlog', { ...waits, kind: 'routine', routine_enabled: true, routine_next_run: firstOfMonth(), routine_schedule: { kind: 'monthly', day: 1, time: '09:00' } }),
  task(8, 'Read entries from a CSV file', 'done', lands(ago(125))),
  task(9, 'Runs that go on after midnight', 'done', lands(yesterday(16))),
  task(10, 'Totals below each week', 'done', lands(yesterday(11))),
  task(11, 'Stay signed in on two computers', 'done', { ...lands(yesterday(9)), project: 'p2' }),
  task(12, 'Hours of a day on the page', 'in_progress', { project: 'p3' }),
];

const change = (n, at) => ({
  task: { id: id(n), title: TASKS.find((t) => t.id === id(n)).title, project: TASKS.find((t) => t.id === id(n)).project }, title: '', commit: String(n).repeat(40).slice(0, 40), came_with: String(n).repeat(40).slice(0, 40), at,
  checks: 'passed', author: 'Changkun Ou', commits: 1, pull: 0, kind: 'feat', breaking: false, entries: [],
});
const waiting = [change(8, ago(125)), change(9, yesterday(16)), change(10, yesterday(11)), change(11, yesterday(9))];
const SHIPPING = {
  coming: [], others: [], others_total: 0,
  repositories: [{
    folder: FOLDER, name: 'agentlog', branch: 'main', url: '', known_at: ago(1), checks: 'passed', failure: null, failed_release: null, waiting, waiting_next: '', waiting_total: 4, by_tag: true,
    releasing: false, next: ['v1.4.1', 'v1.5.0', 'v2.0.0'], releasable: waiting[0].commit, command: '', deployed: [], releases_total: 4,
    releases: [{ tag: 'v1.4.0', at: ago(2 * 1440 + 200), tasks: 7, url: '', commits: 31, kinds: [], live: true }],
  }],
};

/** The block with which the agent asked for a task that has been made since. */
const asked = [];
function proposed(n, text) {
  const made = TASKS.find((t) => t.id === id(n));
  const block = `\`\`\`\`task ${made.title}\n${text}\n\`\`\`\``;
  asked.push({ id: made.id, kind: 'task', title: made.title, text, state: 'done', task: made.id, block });
  made.from_chat = { chat: CHAT, proposal: made.id };
  return block;
}
/** Those of one answer, with the lines at which they are. */
const changesIn = (answer) => asked.filter(({ block }) => answer.includes(block)).map(({ block, ...change }) => (
  { ...change, line: answer.slice(0, answer.indexOf(block)).split('\n').length - 1, lines: block.split('\n').length }));
const person = (text, at) => ({ id: at, role: 'user', content: text, timestamp: at });
/** An answer after so many steps, which took so many minutes. */
const agent = (text, at, steps = 0) => ({
  role: 'assistant', content: text, timestamp: at, changes: changesIn(text),
  events: [
    ...Array.from({ length: steps }, (_, i) => [{ kind: 'tool_start', tool: { id: `${i}`, name: 'Read', input: { file_path: `internal/report/${i}.go` } } }, { kind: 'tool_end', tool: { id: `${i}` } }]).flat(),
    { kind: 'assistant', text }, { kind: 'result', usage: { input_tokens: 210, output_tokens: 940, cache_read_tokens: 88_000, cost_usd: 0.31 } },
  ].map((e) => `${JSON.stringify(e)}\n`).join(''),
});
const MESSAGES = [
  person('Rows of the CSV import are doubled when I run it twice.', yesterday(17)),
  agent(`Each run adds all rows again. This skips a row that is there already, by its time and text:\n\n${proposed(8, 'Skip the rows that are there already.')}`, yesterday(17), 6),
  person('The export leaves out the last day of a month. And from January finance wants the file on the 1st.', yesterday(18)),
  agent(`The export ends when the last day begins, so that day is missing. The file of the month is made from the export, which comes first:\n\n${proposed(1, 'Export the last day, too.')}\n\n${proposed(6, 'Make one file of each month.')}`, yesterday(18), 14),
  person('And the entry of an agent that is still at work? It has no end.', ago(6)),
  agent('I would leave it out, because finance adds up closed days. Tell the agent of the export before you merge.', ago(5), 3),
];
const chat = (n, name, updated, over = {}) => ({ id: id(n), name, created: updated, updated, archived: false, mode: 'spec', project: MONTH, ...over });
const CHATS = [
  chat(90, 'Doubled rows and the last day', ago(5)), chat(91, 'How to round', ago(180)), chat(92, 'What finance needs', yesterday(10)), chat(93, 'Which time zone the week begins in', ago(4 * 1440)),
  chat(94, 'Names of the columns', ago(9 * 1440)), chat(95, 'A first try with Excel', ago(20 * 1440), { archived: true }), chat(96, 'Sign in with a code', ago(300), { project: 'p2' }),
];

const spec = (path, title, status, over = {}) => ({
  path, children: [], is_leaf: true, depth: 0, dispatchable: status === 'validated', blocked_by: [], state: status, project: MONTH, workspace: FOLDER, ...over,
  spec: { title, status, depends_on: [], affects: [], effort: 'small', created: '2026-12-01', updated: '2026-12-20', author: 'changkun', dispatched_task_id: null, path, track: 'report', doc: false },
});
const SPECS = [
  spec('specs/report/month.md', 'The report of a month', 'validated'), spec('specs/report/teams.md', 'One file for each team', 'validated'), spec('specs/report/models.md', 'Hours by model', 'drafted'),
  spec('specs/report/mail.md', 'Send the file by mail', 'drafted'), spec('specs/report/year.md', 'What the year needs', 'vague'), spec('specs/report/csv.md', 'Export as CSV', 'complete'), spec('specs/report/import.md', 'Import from CSV', 'complete'),
];
const tree = (it) => ({ ...it, nodes: SPECS, progress: {}, groups: [{ workspace: FOLDER, label: 'agentlog', progress: {}, nodes: SPECS }] });

const note = (n, name, at, over = {}) => ({ id: `n${n}`, name, project: MONTH, at, people: [], about: '', state: '', open: 0, ...over });
const NOTES = [
  note(1, 'Call with finance', ago(70), { open: 2 }), note(2, 'Columns that finance asks for', yesterday(14)), note(3, 'Which teams want a file of their own', ago(5 * 1440)), note(4, 'Planning of January', ago(8 * 1440)),
];

/** Has the server answer so. Without work there are the projects and nothing in them. */
export const onProject = ({ work = true } = {}) => async (page) => {
  const all = work ? TASKS : [];
  await withEvents({
    // What the demo itself is at would come back otherwise.
    '/tasks/stream': { projects: () => PROJECTS, agents: () => [], snapshot: () => all, 'task-updated': () => all[0] ?? { ...TASKS[0], project: '', status: 'cancelled' } }, '/specs/stream': { snapshot: (it) => tree(it) },
  })(page);
  const answer = (address, json) => page.route(address, (route) => (route.request().method() === 'GET' ? route.fulfill({ json }) : route.fallback()));
  await answer('**/api/o/**/tasks', all);
  await page.route('**/api/inbox', async (route) => {
    const response = await route.fetch();
    const { items: [{ workspace }] } = await response.json();
    const items = all.filter((t) => t.status === 'waiting' && !t.parts).map((t) => ({
      id: t.id, kind: 'task', workspace, project: PROJECTS.find((p) => p.id === MONTH), title: t.title, why: t.result, at: t.updated_at, path: `/projects/${MONTH}?task=${t.id}`, repository: null, task: t,
    }));
    await route.fulfill({ response, json: { items, unread: [] } });
  });
  await answer('**/api/o/**/shipping/release?*', { version: 'v1.5.0', notes: waiting.map((c) => `- ${c.task.title}`).join('\n') });
  await answer('**/api/o/**/agent/sessions?*', { threads: work ? CHATS : [], active_id: work ? CHAT : '', busy_thread_id: '' });
  await answer('**/api/o/**/agent/sessions', { threads: work ? CHATS : [], active_id: work ? CHAT : '', busy_thread_id: '' });
  await answer('**/api/o/**/agent/messages?*', MESSAGES);
  await answer('**/api/o/**/tasks/sizes*', { sizes: { [id(1)]: { files: 3, added: 84, removed: 12 } } });
  await answer('**/api/o/**/tasks/archived?*', { tasks: [], next: '', total: work ? 2 : 0 });
  await answer('**/api/o/**/shipping', work ? SHIPPING : { ...SHIPPING, repositories: [{ ...SHIPPING.repositories[0], waiting: [], waiting_total: 0, releases: [] }] });
  await answer('**/api/o/**/specs/tree*', tree({}));
  await answer('**/api/o/**/notes*', { notes: work ? NOTES : [] });
};
export const PROJECT = `/projects/${MONTH}`;
