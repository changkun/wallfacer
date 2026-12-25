import { beforeEach, expect, test } from 'vitest';
import { alerts, control, FakeEventSource, fill, key, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { Graph, GraphNode, Task } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import MapPage from './MapPage.vue';

const spec = (name: string, status: string, over: Partial<GraphNode> = {}): GraphNode =>
  ({ id: `spec:specs/${name}.md`, kind: 'spec', ref: `specs/${name}.md`, label: name, status, depth: 0, ...over });
const node = (task: Task, over: Partial<GraphNode> = {}): GraphNode =>
  ({ id: `task:${task.id}`, kind: 'task', ref: task.id, label: task.title ?? '', status: task.status, depth: 0, ...over });
const treeOf = (...nodes: unknown[]) => ({ nodes, groups: [{ workspace: '/repo', label: 'repo', nodes, progress: {} }] });
const treeNode = (name: string, over = {}) =>
  ({ path: `specs/${name}.md`, workspace: '/repo', spec: { title: name, status: 'validated' }, children: [], is_leaf: true, depth: 0, dispatchable: true, blocked_by: [], ...over });

const backlog = aTask({ id: 't1', title: 'Add the page' });
const finished = aTask({ id: 't2', title: 'Old work', status: 'done' });
const routine = aTask({ id: 't3', kind: 'routine', title: '', prompt: 'Audit the packages', routine_interval_seconds: 3600, routine_enabled: true });
const GRAPH: Graph = {
  nodes: [spec('Login', 'validated', { available_actions: ['dispatch'] }), spec('Logout', 'drafted', { available_actions: ['validate'] }), node(backlog), node(finished), node(routine, { label: 'Audit the packages' })],
  edges: [{ from: 'spec:specs/Login.md', to: 'spec:specs/Logout.md', kind: 'spec_dep' }],
  critical_path: ['spec:specs/Login.md', 'spec:specs/Logout.md'], blocked: ['spec:specs/Logout.md'],
};

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function open(answers: Parameters<typeof serve>[0] = {}, tasks = [backlog, finished, routine]) {
  const server = serve({ 'GET /api/graph': GRAPH, 'GET /api/config': {}, 'GET /api/specs/tree': treeOf(treeNode('Login'), treeNode('Logout')), 'POST /api/specs/transition': {}, ...answers });
  useTaskStore().replace(tasks);
  const page = await show(MapPage, { pinia, at: '/mission' });
  return { ...page, server };
}
const drawn = () => [...document.querySelectorAll('svg [role="button"]')].map((el) => el.getAttribute('aria-label')!);
const mark = (name: string) => [...document.querySelectorAll<SVGElement>('svg [role="button"]')].find((el) => el.getAttribute('aria-label')!.includes(`“${name}”`))!;
async function select(name: string) {
  mark(name).dispatchEvent(new MouseEvent('click', { bubbles: true }));
  await settle();
}
const details = () => document.querySelector('aside')!;
const box = (label: string) => [...document.querySelectorAll('label')].find((el) => el.textContent!.trim().startsWith(label))!.querySelector('input')!;

test('every spec and task is drawn with its name and its state in words', async () => {
  await open();
  expect(drawn()).toEqual(['Spec “Login”, validated', 'Spec “Logout”, drafted, blocked', 'Task “Add the page”, backlog', 'Routine “Audit the packages”, routine']);
});

test('what is finished is hidden, says so, and stays shown once it was asked for', async () => {
  await open();
  expect(document.body.textContent).toContain('1 hidden: done.');
  await press('Show all');
  expect(drawn()).toContain('Task “Old work”, done');
  await show(MapPage, { pinia, at: '/mission' });
  expect(drawn().filter((n) => n.includes('Old work'))).toHaveLength(2);
});

test('a state is hidden and shown by its box', async () => {
  await open();
  box('Drafted').click();
  await settle();
  expect(drawn().join()).not.toContain('Logout');
  expect(document.body.textContent).toContain('hidden: drafted, done.');
});

test('a search without a result says so', async () => {
  await open();
  await fill(document.querySelector('input[type="search"]')!, 'zebra');
  expect(drawn()).toEqual([]);
  expect(document.body.textContent).toContain('Nothing that is shown has “zebra” in its name.');
  await press('Clear');
  expect(drawn()).toHaveLength(4);
});

test('a graph that could not be loaded is not called empty', async () => {
  await open({ 'GET /api/graph': new Refusal(500, 'The specs could not be read.') });
  expect(alerts()[0]).toContain('The graph could not be loaded. The specs could not be read.');
  expect(document.body.textContent).not.toContain('There are no specs');
});

test('lists that the server leaves out are empty ones', async () => {
  await open({ 'GET /api/graph': { nodes: null, edges: null, critical_path: null, blocked: null } });
  expect(document.body.textContent).toContain('There are no specs and no tasks yet.');
});

test('a spec is validated under its own path, in its own folder, and the graph follows', async () => {
  let status = 'drafted';
  const { server } = await open({
    'GET /api/specs/tree': () => treeOf(treeNode('Login'), treeNode('Logout', { spec: { title: 'Logout', status } })),
    'POST /api/specs/transition': () => { status = 'validated'; return {}; },
  });
  const before = server.sent('GET /api/graph').length;
  await select('Logout');
  await press('Validate', details());
  expect(server.sent('POST /api/specs/transition')).toEqual([{ action: 'validate', path: 'specs/Logout.md', workspace: '/repo' }]);
  expect(server.sent('GET /api/graph')).toHaveLength(before + 1);
});

test('dispatching asks, makes a task and leads to it', async () => {
  const { server, router } = await open({ 'POST /api/specs/transition': { dispatched: [{ spec_path: 'specs/Login.md', task_id: 't9' }], errors: [] } });
  await select('Login');
  await press('Dispatch', details());
  useDialogStore().accept();
  await settle();
  expect(server.sent('POST /api/specs/transition')).toEqual([{ action: 'dispatch', paths: ['specs/Login.md'], workspace: '/repo', run: false }]);
  useToastStore().toasts[0].action!.run();
  await settle();
  expect(router.currentRoute.value.fullPath).toContain('task=t9');
});

test('of two specs at the same path, the one that was selected is changed and opened', async () => {
  const at = (folder: string) => spec('Login', 'drafted', { id: `spec:${folder}/specs/Login.md`, label: `Login of ${folder}`, workspace: folder, available_actions: ['validate'] });
  const group = (workspace: string) => ({ workspace, label: workspace.slice(1), nodes: [treeNode('Login', { workspace })], progress: {} });
  const { server, router } = await open({
    'GET /api/graph': { nodes: [at('/api'), at('/web')], edges: [], critical_path: [], blocked: [] },
    'GET /api/specs/tree': { nodes: [], groups: [group('/api'), group('/web')] },
  });
  await select('Login of /web');
  await press('Validate', details());
  expect(server.sent('POST /api/specs/transition')).toEqual([{ action: 'validate', path: 'specs/Login.md', workspace: '/web' }]);
  await press('Open in Plan', details());
  expect(router.currentRoute.value.query).toEqual({ spec: 'specs/Login.md', folder: '/web' });
});

test('before a dispatch, the specs that should come first are named', async () => {
  const { server } = await open({ 'GET /api/specs/tree': treeOf(treeNode('Login', { blocked_by: ['specs/Logout.md'] }), treeNode('Logout')) });
  await select('Login');
  await press('Dispatch', details());
  expect(useDialogStore().active!.message).toContain('“Logout” has to come first');
  expect(server.sent('POST /api/specs/transition')).toEqual([]);
});

test('undispatching says that a task which still runs is cancelled', async () => {
  const { server } = await open({
    'GET /api/graph': { ...GRAPH, nodes: [spec('Login', 'validated', { available_actions: ['undispatch'] })], edges: [], critical_path: [], blocked: [] },
    'GET /api/specs/tree': treeOf(treeNode('Login', { spec: { title: 'Login', status: 'validated', dispatched_task_id: 't1' } })), 'GET /api/tasks/t1': backlog,
  });
  await select('Login');
  await press('Undispatch', details());
  expect(useDialogStore().active!.message).toContain('Its task is cancelled');
  useDialogStore().accept();
  await settle();
  expect(server.sent('POST /api/specs/transition')).toEqual([{ action: 'undispatch', paths: ['specs/Login.md'], workspace: '/repo' }]);
});

test('a spec that changes elsewhere changes in the graph', async () => {
  const { server } = await open();
  const before = server.sent('GET /api/graph').length;
  FakeEventSource.of('/api/specs/stream').send('snapshot', treeOf(treeNode('Login'), treeNode('Logout', { spec: { title: 'Logout', status: 'complete' } })));
  await settle();
  expect(server.sent('GET /api/graph')).toHaveLength(before + 1);
});

test('a task offers what its card on the board offers', async () => {
  const { server } = await open({ 'PATCH /api/tasks/t1': { ...backlog, status: 'in_progress' } });
  await select('Add the page');
  await press('Start', details());
  expect(server.sent('PATCH /api/tasks/t1')).toEqual([{ status: 'in_progress' }]);
});

test('a routine can be run, and is not offered a start', async () => {
  const { server } = await open({ 'POST /api/routines/t3/trigger': {} });
  await select('Audit the packages');
  expect(() => control('Start', details())).toThrow();
  await press('Run now', details());
  expect(server.sent('POST /api/routines/t3/trigger')).toHaveLength(1);
});

test('the details lead to what a spec waits for', async () => {
  await open();
  await select('Logout');
  expect(details().textContent).toContain('It waits for work that is not done.');
  await press(/^Login/, details());
  expect(mark('Login').getAttribute('aria-pressed')).toBe('true');
  expect(details().textContent).toContain('Needed by');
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
  await open({ 'GET /api/explorer/file': '---\ntitle: Login\nstatus: validated\n---\n# Login\n\nPeople sign in.' });
  await select('Login');
  await press('Open', details());
  const dialog = document.querySelector('[role="dialog"]')!;
  expect(dialog.textContent).toContain('People sign in.');
  expect(dialog.textContent).not.toContain('status: validated');
  await key(document, 'Escape');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

test('a spec is discussed in the chat, which then talks about it', async () => {
  await open();
  await select('Login');
  await press('Discuss', details());
  expect(useSpecStore().focusedSpecPath).toBe('specs/Login.md');
  expect(useChatWindowStore().open).toBe(true);
});

test('a double click opens a task, also one that is not on the board', async () => {
  const old = aTask({ id: 't8', title: 'Put away', status: 'failed', archived: true });
  await open({ 'GET /api/graph': { ...GRAPH, nodes: [node(old)] }, 'GET /api/tasks/t8': old, 'GET /api/tasks/t8/events': [], 'GET /api/tasks/t8/spans': { spans: [] }, 'GET /api/tasks/t8/turn-usage': [] });
  mark('Put away').dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
  await settle();
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Put away');
});

test('what is archived is an outline, and the details and the legend say so', async () => {
  const old = aTask({ id: 't8', title: 'Put away', status: 'failed', archived: true });
  await open({ 'GET /api/graph': { ...GRAPH, nodes: [...GRAPH.nodes!, node(old, { archived: true })] } });
  expect(mark('Put away').getAttribute('aria-label')).toMatch(/failed, archived/);
  expect(mark('Put away').classList).toContain('graph__node--archived');
  expect(mark('Login').classList).not.toContain('graph__node--archived');
  expect(document.querySelector('.key__archived')).toBeTruthy();
  await select('Put away');
  expect(details().textContent).toMatch(/Failed, archived/);
});

test('the graph follows a task that changes elsewhere', async () => {
  const { server } = await open();
  const before = server.sent('GET /api/graph').length;
  useTaskStore().put({ ...backlog, status: 'in_progress' });
  await settle();
  expect(server.sent('GET /api/graph')).toHaveLength(before + 1);
});
