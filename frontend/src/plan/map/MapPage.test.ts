import { beforeEach, describe, expect, test } from 'vitest';
import { h } from 'vue';
import { theText } from '../../../tests/files';
import { alerts, control, FakeStream, field, fill, key, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers } from '../../../tests/page';
import { aSpec, aTree } from '../../../tests/specs';
import { aTask, historyOf } from '../../../tests/task';
import type { Graph, GraphNode, SpecHeader, SpecNode, SpecStatus, Task } from '../../api/types';
import { useChatWindowStore } from '../../chat/chatWindow';
import { useSpecStore } from '../../stores/specs';
import { useTaskStore } from '../../stores/tasks';
import { useDialogStore } from '../../ui/dialog';
import { useToastStore } from '../../ui/toast';
import PlanPage from '../PlanPage.vue';

const spec = (name: string, status: string, over: Partial<GraphNode> = {}): GraphNode =>
  ({ id: `spec:specs/${name}.md`, kind: 'spec', ref: `specs/${name}.md`, label: name, status, ...over });
const node = (task: Task, over: Partial<GraphNode> = {}): GraphNode =>
  ({ id: `task:${task.id}`, kind: 'task', ref: task.id, label: task.title ?? '', status: task.status, ...over });
const treeOf = (...nodes: SpecNode[]) => aTree({ '/repo': nodes });
const treeNode = (name: string, header: Partial<SpecHeader> = {}, node: Partial<SpecNode> = {}) =>
  aSpec(`specs/${name}.md`, { title: name, status: 'validated', ...header }, { dispatchable: true, ...node });

const backlog = aTask({ id: 't1', title: 'Add the page' });
const finished = aTask({ id: 't2', title: 'Old work', status: 'done' });
const routine = aTask({ id: 't3', kind: 'routine', title: '', prompt: 'Audit the packages', routine_interval_seconds: 3600, routine_enabled: true });
const GRAPH: Graph = {
  nodes: [spec('Login', 'validated'), spec('Logout', 'drafted'), node(backlog), node(finished), node(routine, { label: 'Audit the packages' })],
  edges: [{ from: 'spec:specs/Login.md', to: 'spec:specs/Logout.md', kind: 'spec_dep' }],
  blocked: ['spec:specs/Logout.md'],
};

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function open<Call extends string>(answers?: Answers<Call>, tasks = [backlog, finished, routine]) {
  const server = serve({ 'GET /graph': GRAPH, 'GET /api/config': {}, 'GET /specs/tree': treeOf(treeNode('Login'), treeNode('Logout', { status: 'drafted' }, { dispatchable: false })), 'GET /specs/stale-candidates': { candidates: [] }, 'POST /specs/transition': {} }, answers);
  useTaskStore().replace(tasks);
  const page = await show({ render: () => h(PlanPage) }, { pinia, at: '/plan?view=map' });
  return { ...page, server };
}
const drawn = () => [...document.querySelectorAll('svg [role="button"]')].map((el) => el.getAttribute('aria-label')!);
const mark = (name: string) => [...document.querySelectorAll<SVGElement>('svg [role="button"]')].find((el) => el.getAttribute('aria-label')!.includes(`“${name}”`))!;
async function select(name: string) {
  mark(name).dispatchEvent(new MouseEvent('click', { bubbles: true }));
  await settle();
}
const details = () => document.querySelector('aside .node')!;
/** The specs and tasks in their order, each with what its row says. */
const chain = () => [...document.querySelectorAll('.chain > li')].map(textsIn);
const inChain = (name: string) => [...document.querySelectorAll('.chain > li')].find((li) => li.textContent!.includes(name))!;
const box = (label: string) => [...document.querySelectorAll('label')].find((el) => el.textContent!.trim().startsWith(label))!.querySelector('input')!;

test('every spec and task is drawn with its name and its state in words', async () => {
  await open();
  expect(drawn()).toEqual(['Spec “Login”, validated, waiting for you', 'Spec “Logout”, drafted, blocked, waiting for you', 'Task “Add the page”, backlog', 'Routine “Audit the packages”, routine']);
});

test('what is over is hidden until it is asked for, and the choice is kept', async () => {
  await open();
  expect([box('Open').checked, box('Waiting').checked, box('Done').checked]).toEqual([true, true, false]);
  box('Done').click();
  await settle();
  expect(drawn()).toContain('Task “Old work”, done');
  await show(PlanPage, { pinia, at: '/plan?view=map' });
  expect(drawn().filter((n) => n.includes('Old work'))).toHaveLength(2);
});

test('what waits for the person is a part of its own, and has the only ring', async () => {
  const waits = aTask({ id: 't4', title: 'Sum the hours', status: 'waiting' });
  await open({ 'GET /graph': { ...GRAPH, nodes: [...GRAPH.nodes!, node(waits)] } }, [backlog, finished, routine, waits]);
  const ringed = () => [...document.querySelectorAll('.graph__ground--waiting')].map((el) => el.parentElement!.getAttribute('aria-label'));
  expect(ringed()).toEqual(['Spec “Login”, validated, waiting for you', 'Spec “Logout”, drafted, blocked, waiting for you', 'Task “Sum the hours”, waiting']);
  box('Open').click();
  await settle();
  expect(drawn()).toEqual(ringed());
  box('Waiting').click();
  await settle();
  expect(document.querySelector('main')!.textContent).toContain('Nothing to show');
});

test('a state has the mark that it has in the list', async () => {
  await open();
  const markIn = (el: Element) => el.querySelector('.glyph')!.innerHTML;
  expect(markIn(mark('Login'))).toBe(markIn(inChain('Login')).replace(/<title.*?<\/title>/, '<!--v-if-->'));
  const colorOf = (el: Element) => el.querySelector<SVGElement>('.glyph')!.style.color;
  const onMap = colorOf(mark('Login'));
  await press('View');
  await press('List');
  document.querySelector<HTMLElement>('[role="treeitem"]')!.click();
  await settle();
  expect(colorOf([...document.querySelectorAll('[role="treeitem"]')].find((el) => el.textContent!.includes('Login'))!)).toBe(onMap);
});

test('a spec whose code has changed is outdated here too, and its changes are one press away', async () => {
  await open({
    'GET /specs/tree': treeOf(treeNode('Login', { status: 'complete' }), treeNode('Logout', { status: 'drafted' })),
    'GET /graph': { ...GRAPH, nodes: [spec('Login', 'complete'), spec('Logout', 'drafted')] },
    'GET /specs/stale-candidates': { candidates: [{ path: 'specs/Login.md', files: ['src/login.ts'] }] }, 'GET /specs/changes': { patch: '', cut: false },
  });
  expect(drawn()).toContain('Spec “Login”, outdated');
  expect(textsIn(inChain('Login'))).toBe('Outdated Login Outdated Reopen');
  await select('Login');
  await press('Code changed', details());
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('The files are as they were.');
});

test('the archived ones can be added to what is over, and stay there', async () => {
  const asked: string[] = [];
  await open({ 'GET /graph': (_: unknown, url: URL) => { asked.push(url.search); return url.search ? { ...GRAPH, nodes: [...GRAPH.nodes!, spec('Old', 'archived', { archived: true })] } : GRAPH; } });
  expect(document.querySelector('[aria-label="Show"]')!.textContent).not.toContain('Archived');
  box('Done').click();
  await settle();
  expect(drawn().join()).not.toContain('Old”, archived');
  box('Archived').click();
  await settle();
  expect(asked.at(-1)).toContain('archived');
  expect(drawn()).toContain('Spec “Old”, archived');
  await show({ render: () => h(PlanPage) }, { pinia, at: '/plan?view=map' });
  expect(asked.at(-1)).toContain('archived');
});

test('a search without a result says so', async () => {
  await open();
  await fill(field('Find a spec or task'), 'zebra');
  expect(drawn()).toEqual([]);
  expect(document.body.textContent).toContain('No matches for “zebra”.');
  await press('Clear');
  expect(drawn()).toHaveLength(4);
});

test('a graph that could not be loaded is not called empty', async () => {
  await open({ 'GET /graph': new Refusal(500, 'The specs could not be read.') });
  expect(alerts()[0]).toContain('The map could not be loaded. The specs could not be read.');
  expect(document.body.textContent).not.toContain('No specs');
});

test('a graph without specs and tasks says so', async () => {
  await open({ 'GET /graph': { nodes: [], edges: [], blocked: [] } });
  expect(document.body.textContent).toContain('No specs or tasks yet');
});

test('a spec is validated under its own path, in its own folder, and the graph follows', async () => {
  let status: SpecStatus = 'drafted';
  const { server } = await open({
    'GET /specs/tree': () => treeOf(treeNode('Login'), treeNode('Logout', { status })),
    'POST /specs/transition': () => { status = 'validated'; return {}; },
  });
  const before = server.sent('GET /graph').length;
  await select('Logout');
  await press('Validate', details());
  expect(server.sent('POST /specs/transition')).toEqual([{ action: 'validate', path: 'specs/Logout.md', workspace: '/repo' }]);
  expect(server.sent('GET /graph')).toHaveLength(before + 1);
});

test('dispatching asks, makes a task and leads to it', async () => {
  const { server, router } = await open({ 'POST /specs/transition': { dispatched: [{ spec_path: 'specs/Login.md', task_id: 't9' }], errors: [] } });
  await select('Login');
  await press('Dispatch', details());
  useDialogStore().accept();
  await settle();
  expect(server.sent('POST /specs/transition')).toEqual([{ action: 'dispatch', paths: ['specs/Login.md'], workspace: '/repo', run: false }]);
  useToastStore().toasts[0].action!.run();
  await settle();
  expect(router.currentRoute.value.fullPath).toContain('task=t9');
});

test('of two specs at the same path, the one that was selected is changed and opened', async () => {
  const at = (folder: string) => spec('Login', 'drafted', { id: `spec:${folder}/specs/Login.md`, label: `Login of ${folder}`, workspace: folder });
  const { server, router } = await open({
    'GET /graph': { nodes: [at('/api'), at('/web')], edges: [], blocked: [] },
    'GET /specs/tree': aTree({ '/api': [treeNode('Login', { status: 'drafted' })], '/web': [treeNode('Login', { status: 'drafted' })] }),
  });
  await select('Login of /web');
  await press('Validate', details());
  expect(server.sent('POST /specs/transition')).toEqual([{ action: 'validate', path: 'specs/Login.md', workspace: '/web' }]);
  await press('Open', details());
  await press('Open', document.querySelector('[role="dialog"]')!);
  expect(router.currentRoute.value.query).toEqual({ spec: 'specs/Login.md', folder: '/web' });
});

test('before a dispatch, the specs that should come first are named', async () => {
  const { server } = await open({ 'GET /specs/tree': treeOf(treeNode('Login', {}, { blocked_by: ['specs/Logout.md'] }), treeNode('Logout')) });
  await select('Login');
  await press('Dispatch', details());
  expect(useDialogStore().active!.message).toContain('It depends on “Logout”');
  expect(server.sent('POST /specs/transition')).toEqual([]);
});

test('undispatching says that a task which still runs is cancelled', async () => {
  const { server } = await open({
    'GET /graph': { ...GRAPH, nodes: [spec('Login', 'validated')], edges: [], blocked: [] },
    'GET /specs/tree': treeOf(treeNode('Login', { dispatched_task_id: 't1' })), 'GET /tasks/t1': backlog,
  });
  await select('Login');
  await press('More actions', details());
  await press('Undispatch');
  expect(useDialogStore().active!.message).toContain('This cancels its task');
  useDialogStore().accept();
  await settle();
  expect(server.sent('POST /specs/transition')).toEqual([{ action: 'undispatch', paths: ['specs/Login.md'], workspace: '/repo' }]);
});

test('a spec that changes elsewhere changes in the graph', async () => {
  const { server } = await open();
  const before = server.sent('GET /graph').length;
  FakeStream.of('/specs/stream').send('snapshot', treeOf(treeNode('Login'), treeNode('Logout', { status: 'validated' })));
  await settle();
  expect(server.sent('GET /graph')).toHaveLength(before + 1);
});

test('a task offers what its card on the board offers', async () => {
  const { server } = await open({ 'PATCH /tasks/t1': { ...backlog, status: 'in_progress' } });
  await select('Add the page');
  await press('Start', details());
  expect(server.sent('PATCH /tasks/t1')).toEqual([{ status: 'in_progress' }]);
});

const pullIn = (repository: string, number?: number, unknown = false) => ({
  repository, unknown, branch: 'task/1',
  pull_request: number ? { number, title: 'Page', state: 'open' as const, author: 'me', draft: false, html_url: `https://github.com/${repository}/pull/${number}` } : null,
});
test.each([
  ['each repository that it has changed', [pullIn('o/app', 7), pullIn('o/server', 9), pullIn('o/docs'), pullIn('o/site', undefined, true)], [
    'Pull request #7 in o/app is open.', 'Pull request #9 in o/server is open.',
    'There is no pull request in o/docs.', 'The pull request in o/site could not be looked up.',
  ], ['https://github.com/o/app/pull/7', 'https://github.com/o/server/pull/9']],
  ['its only repository', [pullIn('o/app', 7)], ['Pull request #7 is open.'], ['https://github.com/o/app/pull/7']],
  ['none', [pullIn('o/app'), pullIn('o/server')], [], []],
])('a task shows its pull requests: %s', async (_, repositories, text, links) => {
  await open({ 'GET /tasks/t1/pr': { repositories, offered: true } }, [{ ...backlog, status: 'waiting', branch_name: 'task/1' }, finished, routine]);
  await select('Add the page');
  const rows = [...details().querySelectorAll('p')].map((p) => p.textContent!.replace(/\s+/g, ' ').trim());
  expect(rows.filter((row) => row.includes('ull request'))).toEqual(text);
  expect([...details().querySelectorAll('a')].map((a) => a.href)).toEqual(links);
});

test('a routine can be run, and is not offered a start', async () => {
  const { server } = await open({ 'POST /routines/t3/trigger': {} });
  await select('Audit the packages');
  expect(() => control('Start', details())).toThrow();
  await press('Run', details());
  expect(server.sent('POST /routines/t3/trigger')).toHaveLength(1);
});

test('the details lead to what a spec waits for', async () => {
  await open();
  await select('Logout');
  // What it waits for is named once.
  expect(details().textContent!.match(/Blocked by/g)).toHaveLength(1);
  await press(/Login$/, details());
  expect(mark('Login').getAttribute('aria-pressed')).toBe('true');
  expect(details().textContent).toContain('Blocks');
});

test('the details say so when what it waits for is not in the graph', async () => {
  await open({ 'GET /graph': { ...GRAPH, blocked: ['task:t1'] } });
  await select('Add the page');
  expect(details().textContent).toContain('Blocked by unfinished work.');
});

test('the keyboard walks through the graph and selects', async () => {
  await open();
  const reachable = [...document.querySelectorAll<SVGElement>('svg [role="button"][tabindex="0"]')];
  expect(reachable).toHaveLength(1);
  reachable[0].focus();
  await key(reachable[0], 'ArrowRight');
  expect(document.activeElement).toBe(mark('Logout'));
  await key(document.activeElement!, 'Enter');
  expect(mark('Logout').getAttribute('aria-pressed')).toBe('true');
});

test('the text of a spec opens in a dialog, without its header fields', async () => {
  await open({ 'GET /explorer/file': theText('---\ntitle: Login\nstatus: validated\n---\n# Login\n\nPeople sign in.') });
  await select('Login');
  await press('Open', details());
  const dialog = document.querySelector('[role="dialog"]')!;
  expect(dialog.textContent).toContain('People sign in.');
  expect(dialog.textContent).not.toContain('status: validated');
  await key(document, 'Escape');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

test('the chat is about the spec that is selected', async () => {
  await open();
  await select('Login');
  expect(useSpecStore().focusedSpecPath).toBe('specs/Login.md');
  await select('Add the page');
  await select('Logout');
  expect(useSpecStore().focusedSpecPath).toBe('specs/Logout.md');
});

test('a spec that is open over the page is discussed in the chat', async () => {
  await open({ 'GET /explorer/file': theText('# Login') });
  await select('Login');
  await press('Open', details());
  await press('Discuss');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(useSpecStore().focusedSpecPath).toBe('specs/Login.md');
  expect(useChatWindowStore().open).toBe(true);
});

test('a double click opens a task, also one that is not on the board', async () => {
  const old = aTask({ id: 't8', title: 'Put away', status: 'failed', archived: true });
  await open({ 'GET /graph': { ...GRAPH, nodes: [node(old)] }, 'GET /tasks/t8': old, 'GET /tasks/t8/events': historyOf([]), 'GET /tasks/t8/spans': { spans: [] }, 'GET /tasks/t8/turn-usage': [] });
  mark('Put away').dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
  await settle();
  expect(document.querySelector('.open-task[aria-label="Put away"]')!.textContent).toContain('Put away');
  // The map is below it, as it was left.
  expect(document.querySelector('main[aria-label="Map of the plan"]')!.matches('[inert]')).toBe(true);
  await key(document.body, 'Escape');
  expect(document.querySelector('.open-task[aria-label="Put away"]')).toBeNull();
  expect(document.querySelector('main[aria-label="Map of the plan"]')!.matches('[inert]')).toBe(false);
});

test('what is archived says so', async () => {
  const old = aTask({ id: 't8', title: 'Put away', status: 'failed', archived: true });
  await open({ 'GET /graph': { ...GRAPH, nodes: [...GRAPH.nodes!, node(old, { archived: true })] } });
  box('Done').click();
  await settle();
  expect(mark('Put away').getAttribute('aria-label')).toMatch(/failed, archived/);
  expect(mark('Put away').querySelector<SVGElement>('.glyph')!.style.color).toBe('var(--ink-4)');
  await select('Put away');
  expect(details().textContent).toMatch(/Failed, archived/);
});

test('the graph follows a task that changes elsewhere', async () => {
  const { server } = await open();
  const before = server.sent('GET /graph').length;
  useTaskStore().put({ ...backlog, status: 'in_progress' });
  await settle();
  expect(server.sent('GET /graph')).toHaveLength(before + 1);
});

describe('the order of the work', () => {
  const run = aTask({ id: 'r', title: 'Export', status: 'in_progress' });
  const print = aTask({ id: 'p', title: 'Print', depends_on: ['r'] });
  const sum = aTask({ id: 's', title: 'Sum', status: 'failed', failure_category: 'timeout' });
  const WORK: Graph = {
    nodes: [
      spec('Later', 'validated'), spec('Idea', 'vague'), spec('Export spec', 'validated'), spec('Draft', 'drafted'), node(print), node(sum), node(run), node(finished),
    ],
    edges: [
      { from: 'spec:specs/Export spec.md', to: 'task:r', kind: 'dispatch' }, { from: 'spec:specs/Export spec.md', to: 'spec:specs/Later.md', kind: 'spec_dep' },
      { from: 'task:r', to: 'task:p', kind: 'task_dep' }, { from: 'task:t2', to: 'task:s', kind: 'task_dep' },
    ],
    blocked: ['spec:specs/Later.md', 'task:p'],
  };
  const tree = treeOf(
    treeNode('Later', {}, { blocked_by: ['specs/Export spec.md'] }), treeNode('Idea', { status: 'vague' }), treeNode('Export spec', { dispatched_task_id: 'r' }), treeNode('Draft', { status: 'drafted' }),
  );
  const start = (graph = WORK) => open({ 'GET /graph': graph, 'GET /specs/tree': tree }, [run, print, sum, finished]);
  const leads = () => [...document.querySelectorAll('.chain > li')].map((li) => ['follows', 'leads'].filter((c) => li.classList.contains(`chain__row--${c}`)).join());

  test('begins with what runs or waits, and below each is what comes after it, with what holds it up', async () => {
    await start();
    expect(chain()).toEqual([
      'Running Export Running',
      'Validated Later Blocked by Export',
      'Backlog Print Blocked by Export',
      'Drafted Draft Drafted Validate',
      expect.stringMatching(/^Failed Sum .+ (Retry|Resume)$/),
      'Vague Idea Describe what to build and how to test it.',
    ]);
    expect(leads()).toEqual(['leads', 'follows,leads', 'follows', '', '', '']);
  });

  test('has the pull request of a task, which opens without the task', async () => {
    windowIs(390);
    const { router } = await open({ 'GET /graph': WORK, 'GET /specs/tree': tree }, [{ ...run, pulls: { '/repo': { id: 'P7', number: 7, url: 'https://github.example/7' } } }, print, sum, finished]);
    expect(chain()[0]).toBe('Running Export Running #7');
    const link = control('Pull request #7 on GitHub', inChain('Export'));
    expect([link.getAttribute('href'), link.getAttribute('target')]).toEqual(['https://github.example/7', '_blank']);
    link.addEventListener('click', (e) => e.preventDefault());
    link.click();
    await settle();
    expect(router.currentRoute.value.path).toBe('/plan');
  });

  test('has the button of each step in its row', async () => {
    const { server } = await start();
    await press('Validate “Draft”');
    expect(server.sent('POST /specs/transition')).toEqual([{ action: 'validate', path: 'specs/Draft.md', workspace: '/repo' }]);
  });

  test('is all that a phone has, where a row leads to what it names', async () => {
    windowIs(390);
    const { router } = await start();
    expect([document.querySelector('.graph'), chain().length]).toEqual([null, 6]);
    await press('Draft', inChain('Draft'));
    expect(router.currentRoute.value.query).toEqual({ spec: 'specs/Draft.md' });
    await router.push('/plan?view=map');
    await settle();
    await press('Export', inChain('Export'));
    expect(router.currentRoute.value.fullPath).toBe('/board?task=r');
  });

  test('selects in the graph beside it, and marks what is selected', async () => {
    await start();
    await press('Print', inChain('Print'));
    expect(mark('Print').getAttribute('aria-pressed')).toBe('true');
    expect(wordsOf(details())).toContain('Blocked by');
  });

  test('has those that wait for each other in a circle too', async () => {
    const both = { ...WORK, nodes: [node(print), node(run)], edges: [...WORK.edges, { from: 'task:p', to: 'task:r', kind: 'task_dep' as const }] };
    await start(both);
    expect(chain()).toHaveLength(2);
  });
});
