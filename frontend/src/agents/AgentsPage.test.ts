import { beforeEach, expect, test } from 'vitest';
import { atFoot, fieldAtFoot, withFoot } from '../../tests/foot';
import { settingsWith } from '../../tests/models';
import { alerts, aWorkspace, connection, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, textsIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { Agent, Flow, FlowStep, Task } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import PageBar from '../ui/PageBar.vue';
import { sideEnd } from '../ui/sideList';
import Toaster from '../ui/Toaster.vue';
import AgentsPage from './AgentsPage.vue';

const agent = (slug: string, title: string, over: Partial<Agent> = {}): Agent => ({ slug, title, multiturn: false, builtin: false, ...over });
const AGENTS = [
  agent('impl', 'Implementation', { builtin: true, capabilities: ['workspace.write', 'board.context'], multiturn: true }),
  agent('scout', 'Pathfinder', { description: 'Finds the places to change', harness: 'opencode', capabilities: ['workspace.read'] }),
  agent('critic', 'Careful critic'),
  agent('spare', 'Spare'),
  agent('title', 'Title', { builtin: true, every_task: true }),
];
const step = (agent_slug: string, agent_name: string, over: Partial<FlowStep> = {}): FlowStep => ({ agent_slug, agent_name, ...over });
const IMPLEMENT: Flow = { slug: 'implement', name: 'Implement', builtin: true, steps: [step('impl', 'Implementation')] };
const REVIEW: Flow = {
  slug: 'review-twice', name: 'Review twice', builtin: false, description: 'Two looks at it',
  steps: [step('scout', 'Pathfinder'), step('impl', 'Implementation', { input_from: 'scout', optional: true }), step('critic', 'Careful critic', { run_in_parallel_with: ['impl'] })],
};
const TEAM: Flow = { slug: 'team', name: 'Team', builtin: false, dynamic: true, topology: 'mesh', max_handoff_depth: 4, steps: [step('impl', 'Implementation'), step('scout', 'Pathfinder')] };

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
  openWorkspace('w1', ['/work/api']);
});

async function open<Call extends string>(at = '/settings?tab=agents', answers?: Answers<Call>) {
  const server = serve({
    'GET /api/agents': AGENTS, 'GET /api/flows': [IMPLEMENT, REVIEW, TEAM], 'GET /api/definitions/problems': [], 'GET /tasks': [],
    'GET /api/agents/scout': { ...AGENTS[1], prompt_tmpl: 'Look first.' }, 'GET /api/agents/spare': AGENTS[3],
    'POST /api/flows': {}, 'PUT /api/flows/review-twice': {}, 'PUT /api/flows/team': {}, 'DELETE /api/flows/review-twice': null,
    'POST /api/agents': {}, 'PUT /api/agents/scout': {}, 'DELETE /api/agents/spare': null, 'GET /tasks/run-1/turn-usage': [],
    'GET /files': { files: ['api/AGENTS.md', 'api/README.md', 'api/docs/AGENTS.md'] },
  }, answers);
  return { ...await show({ components: { AgentsPage, PageBar, Toaster }, template: '<PageBar name="Settings" /><AgentsPage /><Toaster />' }, { pinia, at }), server };
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');
const section = (name: string) => document.querySelector(`section[aria-label="${name}"]`)!;
/** Back to all of them, and on to one. */
async function goTo(name: RegExp) {
  await press('Agents');
  if (section('All agents')) await press(name);
}
const drawing = () => document.querySelector('[aria-label="Workflow"]')!;
/** The workflow as the list that it is changed in. */
const steps = () => section('Steps').querySelector('ol')!;
/** Its places from top to bottom, without what is between them. */
const places = () => [...steps().children].filter((li) => !li.classList.contains('steps__between')).map(saysOf);
const menu = () => document.querySelector('[role="menu"]')!;
const canSave = () => [...document.querySelectorAll('button')].some((b) => wordsOf(b) === 'Save');
const heading = () => textIn(field('Name'));
const names = (body: unknown) => (body as { steps: { agent_slug: string }[] }).steps.map((s) => s.agent_slug);
async function answer(yes: boolean) {
  const dialog = useDialogStore();
  expect(dialog.active).not.toBeNull();
  const { message } = dialog.active!;
  if (yes) dialog.accept();
  else dialog.dismiss();
  await settle();
  return message;
}

/** The rows of this part of the page, by what a press on them opens. */
const rowsOf = (name: string) => [...section(name).querySelectorAll('.row a')].map(wordsOf);
const row = (of: string, name: string) => control(name, section(of)).closest('li')!;
/** What stands there, without the first letters that are the marks of some. */
function saysOf(el: Element) {
  const said = el.cloneNode(true) as Element;
  for (const mark of said.querySelectorAll('.mark-tile')) mark.remove();
  return textsIn(said);
}
/** The tasks that are on their way, and what is said of each. */
const now = () => [...document.querySelectorAll('section[aria-label="Current tasks"] li')].map(saysOf);
/** New tasks of the workspace get this workflow. */
function takesNew(workflow: string) {
  const { workspace } = aWorkspace('w1', ['/work/api']);
  openWorkspace('w1', ['/work/api'], { workspace: { ...workspace, workflow } });
}

test('the workflow for new tasks is first, and each says in one sentence what happens to a task', async () => {
  takesNew('judged');
  const JUDGED: Flow = { ...REVIEW, slug: 'judged', name: 'Judged', description: '' };
  const { router } = await open('/settings?tab=agents', { 'GET /api/flows': [IMPLEMENT, REVIEW, JUDGED, TEAM] });
  expect(rowsOf('Workflows')).toEqual(['Judged', 'Implement', 'Review twice', 'Team']);
  expect(saysOf(row('Workflows', 'Judged'))).toBe('Judged Default Pathfinder starts, then Implementation and Careful critic');
  expect(saysOf(row('Workflows', 'Review twice'))).toBe('Review twice Two looks at it');
  expect(saysOf(row('Workflows', 'Team'))).toBe('Team Implementation and Pathfinder hand the work to each other');
  expect(section('Current tasks'), 'nothing is on its way').toBeNull();
  await press('Judged', section('Workflows'));
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&workflow=judged');
});

const at = (id: string, title: string, over: Partial<Task>) => aTask({ id, title, flow_id: 'review-twice', ...over });
const works = (agent: string, name = '') => ({ status: 'in_progress' as const, steps: [{ agent, name, turn: 1 }] });
test('the tasks that are on their way have who is at them, and which workflow where that is not the usual one', async () => {
  takesNew('review-twice');
  const TASKS = [
    at('r1', 'Fix the sign-in', { status: 'in_progress', steps: [{ agent: 'scout', turn: 1, outcome: 'done' }, { agent: 'impl', turn: 2 }, { agent: 'critic', name: 'Critic', turn: 3 }] }),
    at('r2', 'Shorten the logs', { status: 'waiting', updated_at: '2026-01-02T10:00:00Z' }),
    at('r3', 'Sort the list', { status: 'failed', updated_at: '2026-01-01T10:00:00Z' }),
    at('r4', 'Merge it', { status: 'committing', updated_at: '2026-01-03T10:00:00Z' }),
    at('r5', 'Done with', { status: 'done' }),
  ];
  useTaskStore().replace(TASKS);
  const { router } = await open();
  expect(now().toSorted()).toEqual(['Failed Sort the list Failed', 'Merging Merge it Merging', 'Running Fix the sign-in Implementation and Critic', 'Waiting Shorten the logs Waits for you']);
  expect(now().slice(2), 'those that wait come last, the longest first').toEqual(['Failed Sort the list Failed', 'Waiting Shorten the logs Waits for you']);
  useTaskStore().replace([...TASKS.slice(0, 1), at('r6', 'Of another', { ...works('scout'), flow_id: 'team' })]);
  await settle();
  expect(now().toSorted()).toEqual(['Running Fix the sign-in Implementation and Critic', 'Running Of another Team · Pathfinder']);
  await press(/Fix the sign-in/, section('Current tasks'));
  expect(router.currentRoute.value.query.task).toBe('r1');
});

test('at most five tasks are listed, and the board has the others', async () => {
  useTaskStore().replace([1, 2, 3, 4, 5].map((n) => at(`r${n}`, `Task ${n}`, works('impl'))));
  const { router } = await open();
  expect(now()).toHaveLength(5);
  useTaskStore().replace([1, 2, 3, 4, 5, 6, 7].map((n) => at(`r${n}`, `Task ${n}`, works('impl'))));
  await settle();
  expect([now().length, now().at(-1)]).toEqual([6, '2 more']);
  await press('2 more');
  expect(router.currentRoute.value.fullPath).toBe('/board');
});

test('one agent alone can take new tasks, and Implement takes those of a workflow that is gone', async () => {
  takesNew('agent/scout');
  const { router } = await open();
  expect(rowsOf('Workflows')).toEqual(['Pathfinder', 'Implement', 'Review twice', 'Team']);
  await press('Pathfinder', section('Workflows'));
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&agent=scout');
  takesNew('gone');
  await router.push('/settings?tab=agents');
  await settle();
  expect(saysOf(row('Workflows', 'Implement'))).toBe('Implement Default Implementation does the task');
});

test('the agents of the person are rows, and nothing that comes with Wallfacer is among them', async () => {
  await open();
  expect(rowsOf('All agents')).toEqual(['Pathfinder', 'Careful critic', 'Spare']);
  expect(saysOf(row('All agents', 'Pathfinder'))).toBe('Pathfinder Finds the places to change');
  expect(text()).not.toMatch(/review-twice|\bimpl\b|\bscout\b|opencode|Templates/);
});

test('without an agent of the person there is a word for it, and still the workflow that does the work', async () => {
  await open('/settings?tab=agents', { 'GET /api/agents': AGENTS.filter((a) => a.builtin), 'GET /api/flows': [IMPLEMENT] });
  expect(textsIn(section('All agents'))).toBe('All agents New No agents yet');
  expect(rowsOf('Workflows')).toEqual(['Implement']);
});

test('a row shows how the last run ended, and when', async () => {
  const at = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
  useTaskStore().replace([
    aTask({ id: 'r1', status: 'done', flow_id: 'team', created_at: at(300), updated_at: at(60), steps: [{ agent: 'scout', turn: 1, outcome: 'not_passed', ended: at(280) }, { agent: 'scout', turn: 2, outcome: 'done', ended: at(180) }] }),
    aTask({ id: 'r2', status: 'failed', flow_id: 'team', created_at: at(200), updated_at: at(120), steps: [{ agent: 'impl', turn: 1, outcome: 'failed', ended: at(120) }] }),
    aTask({ id: 'r3', status: 'backlog', flow_id: 'team', created_at: at(1), steps: [] }),
    aTask({ id: 'r4', status: 'in_progress', flow_id: 'implement', created_at: at(20), updated_at: at(20), steps: [{ agent: 'critic', turn: 1, started: at(20) }] }),
  ]);
  await open();
  const last = (of: string, name: string) => { const run = row(of, name).querySelector('.last-run'); return run && textsIn(run); };
  expect(last('Workflows', 'Team')).toBe('Failed 2h ago');
  // The last thing that it did in the task counts.
  expect(last('All agents', 'Pathfinder')).toBe('Done 3h ago');
  expect(last('All agents', 'Careful critic')).toBe('Running now');
  expect(last('All agents', 'Spare')).toBeNull();
});

test('the page of an agent has its runs alone and in workflows', async () => {
  useTaskStore().replace([
    aTask({ id: 'r1', title: 'In a workflow', status: 'done', flow_id: 'review-twice', steps: [{ agent: 'scout', turn: 1, outcome: 'done' }, { agent: 'impl', turn: 2, outcome: 'done' }] }),
    aTask({ id: 'r2', title: 'Alone', status: 'waiting', flow_id: 'agent/scout', steps: [{ agent: 'scout', turn: 1, outcome: 'done' }] }),
    aTask({ id: 'r3', title: 'Of others', status: 'done', flow_id: 'team', steps: [{ agent: 'critic', turn: 1, outcome: 'done' }] }),
  ]);
  const { router } = await open();
  const runs = () => [...section('Runs').querySelectorAll('.runs__name')].map(wordsOf).sort();
  await router.push('/settings?tab=agents&agent=scout');
  await settle();
  expect(runs()).toEqual(['Alone', 'In a workflow']);
});

test('a template opens as a whole agent, and nothing is saved before the person does it', async () => {
  const { server, router } = await open();
  await press('New agent');
  await press(/^Bug hunter/, section('Templates'));
  expect(heading()).toBe('Bug hunter');
  expect(control('Read-only').getAttribute('aria-pressed')).toBe('true');
  expect(textIn(field('Instructions')).length).toBeGreaterThan(400);
  expect(server.sent('POST /api/agents')).toHaveLength(0);
  await press('Save');
  expect(server.sent('POST /api/agents')[0]).toMatchObject({ slug: 'bug-hunter', icon: 'bug', capabilities: ['workspace.read'] });
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&agent=bug-hunter');
});

test('an agent without files has who can still read them named, by the model that it has', async () => {
  await open('/settings?tab=agents&agent=spare');
  const readers = () => [...document.querySelectorAll('.row-help')].map(wordsOf).at(0);
  expect(readers()).toBe('Grok Build and Other providers can still read files');
  await press('Read-only');
  expect(readers()).toBeUndefined();
  await press('None');
  await press(/^Model/);
  await press(/^Opus/);
  expect(readers()).toBeUndefined();
});

test('a template, a copy and an empty form are left without a question until something is changed', async () => {
  const { router } = await open();
  await press('New agent');
  await press(/^Bug hunter/, section('Templates'));
  expect(canSave()).toBe(true);
  await press('Agents');
  expect(useDialogStore().active).toBeNull();
  await press(/^Pathfinder/, section('All agents'));
  await press('More actions');
  await press('Duplicate', menu());
  expect(canSave()).toBe(true);
  await press('Agents');
  expect(useDialogStore().active).toBeNull();
  await press('New agent');
  await press('Blank', section('Templates'));
  await press('Agents');
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents');

  await press('New agent');
  await press(/^Bug hunter/, section('Templates'));
  await fill(field('Name'), 'Bug finder');
  await press('Agents');
  await answer(false);
  expect(heading()).toBe('Bug finder');
});

test('what was written for a new agent is not left without a question', async () => {
  await open('/settings?tab=agents&new=agent', { 'POST /agents/draft': { title: 'Edge finder', description: '', prompt_tmpl: 'Look for input.' } });
  await fill(field('Purpose'), 'finds missing checks');
  await press('Generate');
  await press('Agents');
  expect(await answer(true)).toBe('This new agent will be lost.');
  await press('New agent');
  await fill(field('Purpose'), 'finds missing checks');
  await press('Blank', section('Templates'));
  await press('Agents');
  await answer(false);
  expect(textIn(field('Instructions'))).toBe('finds missing checks');
});

test('on a phone the purpose of a new agent is written at the foot', async () => {
  windowIs(390);
  const server = serve({ 'GET /api/agents': AGENTS, 'GET /api/flows': [IMPLEMENT], 'GET /api/definitions/problems': [], 'POST /agents/draft': new Refusal(503, 'No agent is set up.') });
  await show(withFoot(AgentsPage), { pinia, at: '/settings?tab=agents&new=agent' });
  expect(fieldAtFoot()).toBe(field('Purpose'));
  await fill(field('Purpose'), 'finds missing checks');
  await press('Generate');
  expect(server.sent('POST /agents/draft')).toEqual([{ purpose: 'finds missing checks' }]);
  expect(atFoot()[0].textContent).toContain('No agent is set up.');
  await press('Blank', section('Templates'));
  expect(textIn(field('Instructions'))).toBe('finds missing checks');
});

test('a copy of a workflow can be saved as it is', async () => {
  const { server } = await open('/settings?tab=agents&workflow=implement');
  await press('Duplicate');
  await press('Save');
  expect(server.sent('POST /api/flows')[0]).toMatchObject({ name: 'Implement (copy)' });
});

test('the icon of an agent is chosen in its form', async () => {
  const { server } = await open('/settings?tab=agents&agent=scout');
  await press('Icon');
  expect(control('First letter of the name').getAttribute('aria-pressed')).toBe('true');
  await press('Magnifier');
  expect(document.querySelector('[aria-label="Icons"]')).toBeNull();
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ icon: 'search' });
});

test('a list that could not be loaded is not called empty', async () => {
  await open('/settings?tab=agents', { 'GET /api/agents': new Refusal(500, 'The disk is full.') });
  expect(alerts()[0]).toContain('The agents and workflows could not be loaded. The disk is full.');
});

test('that the files could not be checked is told only beside the list', async () => {
  let list: Agent[] | Refusal = new Refusal(500, 'The disk is full.');
  await open('/settings?tab=agents', { 'GET /api/definitions/problems': new Refusal(500, 'It broke.'), 'GET /api/agents': () => list });
  expect(alerts()).toEqual([expect.stringContaining('The disk is full.')]);
  list = AGENTS;
  await press('Retry');
  expect(alerts()).toEqual([expect.stringContaining('The agent files could not be checked. It broke.')]);
  await connection('away');
  expect(alerts()).toEqual([]);
  await connection('back');
});

test('files that could not be used are named with the reason', async () => {
  await open('/settings?tab=agents', { 'GET /api/definitions/problems': [{ kind: 'flow', file: 'nightly.yaml', reason: 'line 3: did not find expected key' }] });
  expect(alerts()[0]).toContain('1 file could not be loaded');
  expect(alerts()[0]).toContain('Workflow nightly.yaml line 3: did not find expected key');
});

test('a row opens its workflow, and the way back leads to all of them', async () => {
  const { router } = await open('/settings?tab=agents');
  await press(/^Review twice/);
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&workflow=review-twice');
  expect(heading()).toBe('Review twice');
  await goTo(/^Team/);
  expect(control('Order').textContent).toContain('Handoffs');
  expect(textIn(field('Limit'))).toBe('4');
});

const bar = () => saysOf(document.querySelector('.topbar')!);
test('the bar has the way back to the page, and only the heading names what is open', async () => {
  const { router } = await open('/settings?tab=agents&workflow=review-twice');
  for (const at of ['workflow=review-twice', 'agent=scout', 'workflow=implement', 'new=agent']) {
    await router.push(`/settings?tab=agents&${at}`);
    await settle();
    expect(wordsOf(document.querySelector('.topbar__over')!)).toBe('Agents');
    expect(bar(), 'without the list of the settings').toBe('Agents');
    sideEnd.value = 220;
    await settle();
    expect(bar(), 'with it at the side').toBe('Settings Agents');
    sideEnd.value = 0;
  }
});

test('a phone has the controls of what is open in the bar', async () => {
  windowIs(390);
  const { router } = await open('/settings?tab=agents&agent=scout');
  expect(bar()).toBe('Agents Try');
  await fill(field('Name'), 'Guide');
  expect(bar()).toBe('Agents Save Try');
  await press('Save');
  await router.push('/settings?tab=agents&workflow=implement');
  await settle();
  expect(bar()).toBe('Agents Try');
  await press('More actions');
  await press('Duplicate', menu());
  expect(heading()).toBe('Implement (copy)');
});

test('what is gone is said to be gone', async () => {
  await open('/settings?tab=agents&workflow=gone');
  expect(text()).toContain('Workflow not found');
});

test('a workflow with a missing agent is not saved with it, and the reason is there until something changes', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('lost', '')] }] });
  expect(places()[2]).toBe('lost Not found');
  await fill(field('Name'), 'Better');
  await press('Save');
  expect(alerts()[0]).toBe('The workflow was not saved. The agent “lost” no longer exists. Remove it.');
  expect(server.sent('PUT /api/flows/review-twice')).toHaveLength(0);
  await press(/^lost/, steps());
  await press('Remove');
  expect(alerts()).toEqual([]);
  await press('Save');
  expect(names(server.sent('PUT /api/flows/review-twice')[0])).toEqual(['scout']);
});

test('saving a workflow keeps what each step gets and what runs beside it', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice');
  expect(canSave()).toBe(false);
  await fill(field('Description'), 'Two looks');
  await press('Save');
  const [body] = server.sent('PUT /api/flows/review-twice') as { description: string; steps: unknown[] }[];
  expect(body.description).toBe('Two looks');
  expect(body.steps).toEqual([
    { agent_slug: 'scout', optional: false, input_from: '', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: [] },
    { agent_slug: 'impl', optional: true, input_from: 'scout', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: ['critic'] },
    { agent_slug: 'critic', optional: false, input_from: '', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: ['impl'] },
  ]);
  expect(canSave()).toBe(false);
});

test('an agent can judge the work and send it back, which the list has as a line', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('impl', 'Implementation'), step('critic', 'Careful critic')] }] });
  expect(places()).toEqual(['Task', 'Pathfinder Finds the places to change', 'Implementation', 'Careful critic', 'You']);
  await press(/^Careful critic/, steps());
  await press('Send back');
  expect(control('Send back to').textContent).toContain('Implementation');
  await press('Rounds');
  await press('2', document.querySelector('[role=listbox]')!);
  await press(/^Careful critic/, steps());
  expect(places()[3]).toBe('Careful critic Back to Implementation, at most 2 times');
  expect(drawing().textContent).toContain('at most 2 times');
  await press('Save');
  expect((server.sent('PUT /api/flows/review-twice')[0] as { steps: unknown[] }).steps[2]).toMatchObject({ agent_slug: 'critic', back_to: 'impl', at_most: 2 });
});

test('the settings of one agent are open at a time, in its row', async () => {
  await open('/settings?tab=agents&workflow=review-twice');
  const settings = () => [...steps().querySelectorAll('[role="group"]')].map((g) => g.getAttribute('aria-label'));
  expect(settings()).toEqual([]);
  await press(/^Pathfinder/, steps());
  expect(settings()).toEqual(['Pathfinder']);
  expect(control(/^Pathfinder/, steps()).getAttribute('aria-expanded')).toBe('true');
  await press(/^Careful critic/, steps());
  expect(settings()).toEqual(['Careful critic']);
  await press(/^Careful critic/, steps());
  expect(settings()).toEqual([]);
});

test('agents that work at the same time share a place, and each has its own way back', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('impl', 'Implementation'), step('critic', 'Careful critic', { back_to: 'impl', at_most: 1 }), step('scout', 'Pathfinder')] }] });
  await press(/^Pathfinder/, steps());
  await press(/^Parallel with/);
  await press(/^Pathfinder/, steps());
  expect(places()).toEqual(['Task', 'Implementation', 'Careful critic Pathfinder Careful critic · Back to Implementation, at most 1 time', 'You']);
  await press('Save');
  expect((server.sent('PUT /api/flows/review-twice')[0] as { steps: unknown[] }).steps[2]).toMatchObject({ agent_slug: 'scout', run_in_parallel_with: ['critic'] });
});

const facts = (name: string) => [...steps().querySelectorAll(`[role="group"][aria-label="${name}"] > .row`)].map(saysOf);
test('the workflow that comes with Wallfacer is only read, and shows what its agent works with', async () => {
  const { router } = await open('/settings?tab=agents&workflow=implement');
  for (const name of ['Add agent', 'Order', 'Save', 'Remove', 'Open agent']) expect(() => control(name)).toThrow();
  expect(facts('Implementation')).toEqual(['Model Same as the task', 'Instructions AGENTS.md']);
  await press('AGENTS.md');
  expect(router.currentRoute.value).toMatchObject({ path: '/files', query: { file: '/work/api/AGENTS.md' } });
  await router.push('/settings?tab=agents&workflow=implement');
  await settle();
  await press(/^Model/, steps());
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=models');
});

test('an agent without a page has no way to one, and its place in a workflow is set as any other', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'GET /files': { files: ['api/README.md'] } });
  await press(/^Implementation/, steps());
  expect(facts('Implementation').slice(0, 2)).toEqual(['Model Same as the task', 'Instructions None']);
  expect(() => control('Open agent')).toThrow();
  await press('Optional');
  await press('Save');
  expect((server.sent('PUT /api/flows/review-twice')[0] as { steps: unknown[] }).steps[1]).toMatchObject({ agent_slug: 'impl', optional: false });
  await press(/^Pathfinder/, steps());
  expect(control('Open agent')).toBeTruthy();
  expect(facts('Pathfinder').join()).not.toMatch(/Model|Instructions/);
});

test('files of two folders are told apart', async () => {
  openWorkspace('w1', ['/work/api', '/work/web']);
  await open('/settings?tab=agents&workflow=implement', { 'GET /files': { files: ['api/AGENTS.md', 'web/CLAUDE.md', 'web/src/CLAUDE.md'] } });
  expect(facts('Implementation')[1]).toBe('Instructions api/AGENTS.md web/CLAUDE.md');
});

test('an agent that judges the work ends the run when it fails', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('critic', 'Careful critic', { optional: true })] }] });
  await press(/^Careful critic/, steps());
  expect(control('Optional').getAttribute('aria-checked')).toBe('true');
  await press('Send back');
  expect(() => control('Optional')).toThrow();
  await press('Save');
  expect((server.sent('PUT /api/flows/review-twice')[0] as { steps: unknown[] }).steps[1]).toMatchObject({ back_to: 'scout', optional: false });
  await press('Send back');
  expect(control('Optional').getAttribute('aria-checked')).toBe('false');
});

test('what is written while a workflow is being saved is still to be saved', async () => {
  let done = () => {};
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'PUT /api/flows/review-twice': () => new Promise((resolve) => { done = () => resolve({}); }) });
  await fill(field('Description'), 'Two looks');
  await press('Save');
  await fill(field('Description'), 'Two looks at it all');
  done();
  await settle();
  expect(canSave()).toBe(true);
  await press('Save');
  done();
  await settle();
  expect(server.sent('PUT /api/flows/review-twice')[1]).toMatchObject({ description: 'Two looks at it all' });
  expect(canSave()).toBe(false);
});

test('an agent gets the task with all answers, with one of them, or alone', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('impl', 'Implementation'), step('critic', 'Careful critic', { task_only: true })] }] });
  const saved = () => (server.sent('PUT /api/flows/review-twice').at(-1) as { steps: unknown[] }).steps[2];
  await press(/^Careful critic/, steps());
  expect(control('Input').textContent).toContain('Task');
  await press('Input');
  await press('Pathfinder', document.querySelector('[role=listbox]')!);
  await press('Save');
  expect(saved()).toMatchObject({ input_from: 'scout', task_only: false });
  await press('Input');
  await press('Task', document.querySelector('[role=listbox]')!);
  await press('Save');
  expect(saved()).toMatchObject({ input_from: '', task_only: true });
  // The first one has nothing else to get, and nobody to work beside or to send back to.
  await press(/^Pathfinder/, steps());
  for (const name of ['Input', /^Parallel with/, 'Send back']) expect(() => control(name)).toThrow();
});

test('a workflow goes back to a fixed order for good', async () => {
  const { server } = await open('/settings?tab=agents&workflow=team');
  await press('Order');
  await press(/^Sequence/);
  await press('Save');
  expect(server.sent('PUT /api/flows/team')[0]).toMatchObject({ dynamic: false });
});

test('a new workflow is put together in the list and saved under a short name', async () => {
  const { server, router } = await open();
  await press('New workflow');
  await press('Save');
  expect(alerts()[0]).toBe('The workflow was not saved. Enter a name.');
  await fill(field('Name'), 'Scout first');
  expect(places()).toEqual(['Task', 'You']);
  await press('Add agent', steps());
  await press(/^Pathfinder/, menu());
  // Before it, and between the two.
  await press('Add agent', steps());
  await press(/^Careful critic/, menu());
  steps().querySelectorAll<HTMLElement>('[aria-label="Add agent"]')[1].click();
  await settle();
  expect([...menu().querySelectorAll('[role="menuitem"]')].map(saysOf)).toEqual(['Implementation', 'Spare']);
  expect(menu().querySelectorAll('.mark-tile')).toHaveLength(2);
  await press('Spare', menu());
  expect(places()).toEqual(['Task', 'Careful critic', 'Spare', 'Pathfinder Finds the places to change', 'You']);
  await press('Save');
  const [body] = server.sent('POST /api/flows');
  expect(body).toMatchObject({ slug: 'scout-first', name: 'Scout first' });
  expect(names(body)).toEqual(['critic', 'spare', 'scout']);
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&workflow=scout-first');
});

test('the first agent gives the others their parts, and another one can be the first', async () => {
  const { server } = await open('/settings?tab=agents&workflow=team', { 'GET /api/flows': [{ ...TEAM, topology: 'orchestrator-worker', steps: [step('impl', 'Implementation'), step('scout', 'Pathfinder'), step('critic', 'Careful critic')] }] });
  expect(places()).toEqual(['Task', 'Implementation', 'Pathfinder Careful critic', 'You']);
  await press(/^Careful critic/, steps());
  for (const name of ['Move earlier', 'Send back']) expect(() => control(name)).toThrow();
  await press('Make first');
  await press('Add agent', steps());
  await press('Spare', menu());
  await press('Save');
  expect(names(server.sent('PUT /api/flows/team')[0])).toEqual(['critic', 'impl', 'scout', 'spare']);
});

test('the order changes with the agent that is chosen', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice');
  await press(/^Pathfinder/, steps());
  expect(control('Move earlier')).toHaveProperty('disabled', true);
  await press('Move later');
  // It is the last one now, so the way back is at hand.
  expect(control('Move later')).toHaveProperty('disabled', true);
  expect(document.activeElement).toBe(control('Move earlier'));
  await press('Save');
  expect(names(server.sent('PUT /api/flows/review-twice')[0])).toEqual(['impl', 'critic', 'scout']);
});

test('a copy that the server refuses stays with the reason', async () => {
  await open('/settings?tab=agents&workflow=implement', { 'POST /api/flows': new Refusal(409, 'There is already a file for this workflow, and it cannot be read.', 'flow_file_taken') });
  await press('Duplicate');
  expect(heading()).toBe('Implement (copy)');
  await fill(field('Name'), 'Mine');
  await press('Save');
  expect(alerts()[0]).toBe('The workflow was not saved. There is already a file for this workflow, and it cannot be read.');
  expect(heading()).toBe('Mine');
});

test('a changed workflow is not left without a question', async () => {
  const { router } = await open('/settings?tab=agents&workflow=review-twice');
  await fill(field('Name'), 'Review three times');
  void router.push('/board');
  await settle();
  expect(await answer(false)).toBe('Your changes to this workflow will be lost.');
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&workflow=review-twice');
  await goTo(/^Team/);
  await answer(false);
  expect(heading()).toBe('Review three times');
  await press('Agents');
  await answer(true);
  expect(rowsOf('Workflows')).toContain('Review twice');
});

test('a workflow is deleted after a question, and a built-in one cannot be', async () => {
  const { server, router } = await open('/settings?tab=agents&workflow=implement');
  await press('More actions');
  expect(() => control('Delete', menu())).toThrow();
  await goTo(/^Review twice/);
  await press('More actions');
  await press('Delete', menu());
  expect(await answer(true)).toContain('will run with a single agent');
  expect(server.sent('DELETE /api/flows/review-twice')).toHaveLength(1);
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents');
});

test('a workflow becomes the one for new tasks', async () => {
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'PUT /api/workspaces/w1': {}, 'GET /api/workspaces': { workspaces: [] } });
  await press('More actions');
  await press('Default', menu());
  expect(server.sent('PUT /api/workspaces/w1')).toEqual([{ workflow: 'review-twice' }]);
});

test('a workflow is tried with a task that starts at once', async () => {
  const { server, router } = await open('/settings?tab=agents&workflow=review-twice', { 'POST /tasks': aTask({ id: 'run-1', flow_id: 'review-twice', status: 'in_progress' }) });
  await press('Try');
  expect(control('Start')).toHaveProperty('disabled', true);
  await fill(field('Task'), 'Mend the login');
  await press('Start');
  expect(server.sent('POST /tasks')[0]).toMatchObject({ prompt: 'Mend the login', flow: 'review-twice', start: true });
  expect(router.currentRoute.value.query.run).toBe('run-1');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

test('on a phone the task that a workflow is tried with is written at the foot', async () => {
  windowIs(390);
  const { server } = await open('/settings?tab=agents&workflow=review-twice', { 'POST /tasks': new Refusal(400, 'The model is not known.') });
  await press('Try');
  expect(fieldAtFoot()).toBe(field('Task'));
  expect(control('Start')).toHaveProperty('disabled', true);
  await fill(field('Task'), 'Mend the login');
  await press('Start');
  expect(server.sent('POST /tasks')).toMatchObject([{ prompt: 'Mend the login', flow: 'review-twice', start: true }]);
  expect(alerts()).toEqual(['The task was not started. The model is not known.']);
});

test('a run is put on the drawing', async () => {
  useTaskStore().replace([
    aTask({ id: 'run-1', title: '', prompt: 'Mend the login\nand more', status: 'done', flow_id: 'team', steps: [{ agent: 'impl', turn: 1, outcome: 'done' }, { agent: 'scout', turn: 2, outcome: 'not_passed' }] }),
    aTask({ id: 'run-2', title: 'Of another', flow_id: 'review-twice', steps: [{ agent: 'impl', turn: 1, outcome: 'done' }] }),
    aTask({ id: 'run-3', title: 'Not begun', flow_id: 'team', steps: [] }),
  ]);
  await open('/settings?tab=agents&workflow=team', { 'GET /tasks/run-1/turn-usage': [{ turn: 1, timestamp: new Date().toISOString(), cost_usd: 0.25, sub_agent: 'implementation' }] });
  expect(text()).not.toMatch(/Of another|Not begun/);
  await press(/^Done\s*Mend the login/);
  expect(saysOf(drawing())).toMatch(/Implementation Done \$0\.25 .*Pathfinder Not passed/);
  expect(places()[1]).toBe('Implementation');
  await press(/^Done\s*Mend the login/);
  expect(drawing().textContent).not.toContain('Done');
  expect(drawing().querySelectorAll('.mark-tile'), 'the task, two agents and the person').toHaveLength(4);
});

test('a phone has no drawing: a run opens as the task, and one that was tried is in the list', async () => {
  windowIs(390);
  useTaskStore().replace([aTask({ id: 'run-1', title: 'Mend the login', status: 'done', flow_id: 'team', steps: [{ agent: 'impl', turn: 1, outcome: 'done' }, { agent: 'scout', turn: 2, outcome: 'not_passed' }] })]);
  const { router } = await open('/settings?tab=agents&workflow=team&run=run-1');
  expect(drawing()).toBeNull();
  expect(places().slice(1, 3)).toEqual(['Implementation Done', 'Pathfinder Finds the places to change Not passed']);
  await press(/Mend the login/, section('Runs'));
  expect(router.currentRoute.value.query.task).toBe('run-1');
});

test('an agent has a page, and gets another model in the place of the program in its file', async () => {
  const { server, router } = await open();
  await press(/^Pathfinder/);
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&agent=scout');
  expect(textIn(field('Instructions'))).toBe('Look first.');
  expect(control(/^Model:/).title).toBe('Model: OpenCode');
  await press(/^Model:/);
  expect(control('Same as the task')).toBeTruthy();
  await press(/^Grok Build/);
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ slug: 'scout', model: 'grok', harness: '', capabilities: ['workspace.read'], prompt_tmpl: 'Look first.' });
});

test('an agent that only reads can be allowed to change files', async () => {
  const { server } = await open('/settings?tab=agents&agent=scout');
  expect(control('Read-only').getAttribute('aria-pressed')).toBe('true');
  await press('Write');
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ capabilities: ['workspace.write'] });
});

test('an address of an agent that comes with Wallfacer leads to where its work is', async () => {
  const { router } = await open('/settings?tab=agents&agent=impl');
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&workflow=implement');
  expect(facts('Implementation')).toHaveLength(2);
  await router.push('/settings?tab=agents&agent=title');
  await settle();
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=execution');
});

test('an agent that a workflow uses is not deleted', async () => {
  await open('/settings?tab=agents&agent=scout', { 'DELETE /api/agents/spare': new Refusal(409, 'A workflow uses this agent.', 'agent_in_use', { flows: ['Nightly', 'Weekly'] }) });
  expect([...document.querySelectorAll('.row')].map(wordsOf).find((row) => row.startsWith('Workflows'))).toContain('Review twice, Team');
  await press('More actions');
  expect(control(/^Delete/, menu()).getAttribute('aria-disabled')).toBe('true');
  await goTo(/^Spare/);
  await press('More actions');
  await press('Delete', menu());
  await answer(true);
  expect(alerts()[0]).toBe('The agent was not deleted. It is used by “Nightly” and “Weekly”. Remove it there first.');
});

test('an agent is drafted from what it should be good at, and nothing is saved before the person has looked', async () => {
  const { server, router } = await open('/settings?tab=agents&new=agent', {
    'POST /agents/draft': { title: 'Edge finder', description: 'Finds missing input checks', prompt_tmpl: 'Look for input.', capabilities: ['workspace.read'] },
  });
  await fill(field('Purpose'), 'finds missing checks');
  await press('Generate');
  expect(server.sent('POST /agents/draft')).toEqual([{ purpose: 'finds missing checks' }]);
  expect(heading()).toBe('Edge finder');
  expect(control('Read-only').getAttribute('aria-pressed')).toBe('true');
  expect(server.sent('POST /api/agents')).toHaveLength(0);
  await fill(field('Instructions'), 'Look for input that nobody checks.');
  await press('Save');
  expect(server.sent('POST /api/agents')[0]).toMatchObject({ slug: 'edge-finder', prompt_tmpl: 'Look for input that nobody checks.', capabilities: ['workspace.read'] });
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&agent=edge-finder');
});

test('when no draft came, the reason is said and the words stay', async () => {
  await open('/settings?tab=agents&new=agent', { 'POST /agents/draft': new Refusal(502, 'The agent was not drafted.', 'agent_not_drafted', { problem: 'no_agent' }) });
  await fill(field('Purpose'), 'finds missing checks');
  await press('Generate');
  expect(alerts()[0]).toBe('The agent was not generated. The model is not connected. Choose another one in Settings › Models.');
  await press('Blank', section('Templates'));
  expect(textIn(field('Instructions'))).toBe('finds missing checks');
});

test('it asks before the page is left with an agent that is not saved', async () => {
  const { router } = await open('/settings?tab=agents&new=agent');
  await press('Blank', section('Templates'));
  await fill(field('Name'), 'Half an agent');
  const leaving = router.push('/board');
  await settle();
  await answer(false);
  await leaving;
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&new=agent');
  expect(heading()).toBe('Half an agent');
});
