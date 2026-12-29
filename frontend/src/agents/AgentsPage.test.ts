import { beforeEach, expect, test } from 'vitest';
import { settingsWith } from '../../tests/models';
import { alerts, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { Agent, Flow, FlowStep } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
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

async function open<Call extends string>(at = '/agents', answers?: Answers<Call>) {
  const server = serve({
    'GET /api/agents': AGENTS, 'GET /api/flows': [IMPLEMENT, REVIEW, TEAM], 'GET /api/definitions/problems': [], 'GET /tasks': [],
    'GET /api/agents/impl': AGENTS[0], 'GET /api/agents/scout': { ...AGENTS[1], prompt_tmpl: 'Look first.' }, 'GET /api/agents/spare': AGENTS[3],
    'POST /api/flows': {}, 'PUT /api/flows/review-twice': {}, 'PUT /api/flows/team': {}, 'DELETE /api/flows/review-twice': null,
    'POST /api/agents': {}, 'PUT /api/agents/scout': {}, 'DELETE /api/agents/spare': null, 'GET /tasks/run-1/turn-usage': [],
  }, answers);
  return { ...await show({ components: { AgentsPage, Toaster }, template: '<AgentsPage /><Toaster />' }, { pinia, at }), server };
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');
const list = () => document.querySelector('nav[aria-label="Agents and workflows"]')!;
const drawing = () => document.querySelector('[aria-label="Drawing of the workflow"]')!;
const menu = () => document.querySelector('[role="menu"]')!;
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

test('workflows and agents are listed by what they are called, and those of every task apart', async () => {
  await open();
  const groups = [...list().querySelectorAll('section')].map((s) => [wordsOf(s.querySelector('h2')!), ...[...s.querySelectorAll('.page-list__name')].map(wordsOf)]);
  expect(groups).toEqual([
    ['Workflows', 'ImplementDefault', 'Review twice', 'Team'],
    ['Agents', 'Implementation', 'Pathfinder', 'Careful critic', 'Spare'],
    ['For every task', 'Title'],
  ]);
  expect(text()).not.toMatch(/review-twice|\bimpl\b|\bscout\b|opencode/);
});

test('a list that could not be loaded is not called empty', async () => {
  await open('/agents', { 'GET /api/agents': new Refusal(500, 'The disk is full.') });
  expect(alerts()[0]).toContain('The agents and workflows could not be loaded. The disk is full.');
});

test('files that could not be used are named with the reason', async () => {
  await open('/agents', { 'GET /api/definitions/problems': [{ kind: 'flow', file: 'nightly.yaml', reason: 'line 3: did not find expected key' }] });
  expect(alerts()[0]).toContain('1 file could not be used');
  expect(alerts()[0]).toContain('Workflow nightly.yaml line 3: did not find expected key');
});

test('the page begins with the workflow of new tasks, and the address names any other', async () => {
  const { router } = await open('/agents');
  expect(document.querySelector('h1')!.textContent).toBe('Implement');
  await press(/^Review twice/, list());
  expect(router.currentRoute.value.path).toBe('/agents/workflow/review-twice');
  expect(heading()).toBe('Review twice');
  await press(/^Team/, list());
  expect(control('How the agents share the work').textContent).toContain('and hand it on to each other');
  expect(textIn(field('How often in a row'))).toBe('4');
});

test('where the page is narrow, a choice has the names, and what makes a new one', async () => {
  windowIs(390);
  const { router } = await open('/agents/workflow/team');
  await press('Agent or workflow');
  await press(/^New agent/, document.querySelector('[role="listbox"]')!);
  expect(router.currentRoute.value.path).toBe('/agents/new/agent');
});

test('what is gone is said to be gone', async () => {
  await open('/agents/workflow/gone');
  expect(text()).toContain('This workflow is gone');
});

test('a workflow with a missing agent says so and cannot be saved with it', async () => {
  await open('/agents/workflow/review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('lost', '')] }] });
  expect(control(/^lost/, drawing()).textContent).toContain('No such agent');
  await fill(field('Name'), 'Better');
  expect(control('Save').title).toContain('There is no agent “lost” any more.');
  expect(control('Save')).toHaveProperty('disabled', true);
  await press(/^lost/, drawing());
  await press('Take out');
  expect(control('Save')).toHaveProperty('disabled', false);
});

test('saving a workflow keeps what each step gets and what runs beside it', async () => {
  const { server } = await open('/agents/workflow/review-twice');
  expect(control('Save')).toHaveProperty('disabled', true);
  await fill(field('What it is for'), 'Two looks');
  await press('Save');
  const [body] = server.sent('PUT /api/flows/review-twice') as { description: string; steps: unknown[] }[];
  expect(body.description).toBe('Two looks');
  expect(body.steps).toEqual([
    { agent_slug: 'scout', optional: false, input_from: '', back_to: '', at_most: 0, run_in_parallel_with: [] },
    { agent_slug: 'impl', optional: true, input_from: 'scout', back_to: '', at_most: 0, run_in_parallel_with: ['critic'] },
    { agent_slug: 'critic', optional: false, input_from: '', back_to: '', at_most: 0, run_in_parallel_with: ['impl'] },
  ]);
  expect(control('Save')).toHaveProperty('disabled', true);
});

test('an agent can judge the work and send it back', async () => {
  const { server } = await open('/agents/workflow/review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('impl', 'Implementation'), step('critic', 'Careful critic')] }] });
  await press(/^Careful critic/, drawing());
  await press(/^Sends the work back/);
  expect(control('Who gets the work again').textContent).toContain('Implementation');
  await fill(field('How often at most'), '2');
  expect(drawing().textContent).toContain('at most 2 times');
  expect(control(/^Careful critic/, drawing()).textContent).toContain('Judges the work');
  await press('Save');
  expect((server.sent('PUT /api/flows/review-twice')[0] as { steps: unknown[] }).steps[2]).toMatchObject({ agent_slug: 'critic', back_to: 'impl', at_most: 2 });
});

test('a workflow goes back to a fixed order for good', async () => {
  const { server } = await open('/agents/workflow/team');
  await press('How the agents share the work');
  await press(/^in the order of the drawing/);
  await press('Save');
  expect(server.sent('PUT /api/flows/team')[0]).toMatchObject({ dynamic: false });
});

test('a new workflow is put together on the drawing and saved under a short name', async () => {
  const { server, router } = await open();
  await press('New workflow', list());
  expect(control('Save').title).toBe('Give the workflow a name.');
  await fill(field('Name'), 'Scout first');
  await press('Put an agent in here', drawing());
  await press(/^Pathfinder/, menu());
  // Before the first one.
  await press('Put an agent in here', drawing());
  await press(/^Careful critic/, menu());
  await press('Save');
  const [body] = server.sent('POST /api/flows');
  expect(body).toMatchObject({ slug: 'scout-first', name: 'Scout first' });
  expect(names(body)).toEqual(['critic', 'scout']);
  expect(router.currentRoute.value.path).toBe('/agents/workflow/scout-first');
});

test('the order changes with the agent that is chosen', async () => {
  const { server } = await open('/agents/workflow/review-twice');
  await press(/^Pathfinder/, drawing());
  expect(control('Earlier')).toHaveProperty('disabled', true);
  await press('Later');
  await press('Save');
  expect(names(server.sent('PUT /api/flows/review-twice')[0])).toEqual(['impl', 'critic', 'scout']);
});

test('a copy that the server refuses stays with the reason', async () => {
  await open('/agents', { 'POST /api/flows': new Refusal(409, 'There is already a file for this workflow, and it cannot be read.', 'flow_file_taken') });
  await press('Make a copy');
  expect(heading()).toBe('Implement (copy)');
  await fill(field('Name'), 'Mine');
  await press('Save');
  expect(alerts()[0]).toBe('The workflow was not saved. There is already a file for this workflow, and it cannot be read.');
  expect(heading()).toBe('Mine');
});

test('a changed workflow is not left without a question', async () => {
  const { router } = await open('/agents/workflow/review-twice');
  await fill(field('Name'), 'Review three times');
  void router.push('/board');
  await settle();
  expect(await answer(false)).toBe('What you changed in this workflow is lost.');
  expect(router.currentRoute.value.path).toBe('/agents/workflow/review-twice');
  await press(/^Team/, list());
  await answer(false);
  expect(heading()).toBe('Review three times');
  await press(/^Team/, list());
  await answer(true);
  expect(heading()).toBe('Team');
});

test('a workflow is deleted after a question, and a built-in one cannot be', async () => {
  const { server, router } = await open('/agents/workflow/implement');
  await press('More for the workflow');
  expect(() => control('Delete', menu())).toThrow();
  await press(/^Review twice/, list());
  await press('More for the workflow');
  await press('Delete', menu());
  expect(await answer(true)).toContain('one agent does the work from then on');
  expect(server.sent('DELETE /api/flows/review-twice')).toHaveLength(1);
  expect(router.currentRoute.value.path).toBe('/agents');
});

test('a workflow becomes the one for new tasks', async () => {
  const { server } = await open('/agents/workflow/review-twice', { 'PUT /api/workspaces/w1': {}, 'GET /api/workspaces': { workspaces: [] } });
  await press('More for the workflow');
  await press(/^Use as the default/, menu());
  expect(server.sent('PUT /api/workspaces/w1')).toEqual([{ workflow: 'review-twice' }]);
});

test('a workflow is tried with a task that starts at once', async () => {
  const { server, router } = await open('/agents/workflow/review-twice', { 'POST /tasks': aTask({ id: 'run-1', flow_id: 'review-twice' }), 'PATCH /tasks/run-1': {} });
  await press('Try it');
  expect(control('Start')).toHaveProperty('disabled', true);
  await fill(field('What it should work on'), 'Mend the login');
  await press('Start');
  expect(server.sent('POST /tasks')[0]).toMatchObject({ prompt: 'Mend the login', flow: 'review-twice' });
  expect(server.sent('PATCH /tasks/run-1')).toEqual([{ status: 'in_progress' }]);
  expect(router.currentRoute.value.query.run).toBe('run-1');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

test('a run is put on the drawing', async () => {
  useTaskStore().replace([
    aTask({ id: 'run-1', title: '', prompt: 'Mend the login\nand more', status: 'done', flow_id: 'team', steps: [{ agent: 'impl', turn: 1, outcome: 'done' }, { agent: 'scout', turn: 2, outcome: 'not_passed' }] }),
    aTask({ id: 'run-2', title: 'Of another', flow_id: 'review-twice', steps: [{ agent: 'impl', turn: 1, outcome: 'done' }] }),
    aTask({ id: 'run-3', title: 'Not begun', flow_id: 'team', steps: [] }),
  ]);
  await open('/agents/workflow/team', { 'GET /tasks/run-1/turn-usage': [{ turn: 1, timestamp: new Date().toISOString(), cost_usd: 0.25, sub_agent: 'implementation' }] });
  expect(text()).not.toMatch(/Of another|Not begun/);
  await press(/^Mend the login/);
  expect(control(/^Implementation/, drawing()).textContent).toMatch(/Done.*\$0\.25/);
  expect(control(/^Pathfinder/, drawing()).textContent).toContain('Not passed');
  await press(/^Mend the login/);
  expect(drawing().textContent).not.toContain('Done');
});

test('an agent has a page, and gets another model in the place of the program in its file', async () => {
  const { server, router } = await open();
  await press(/^Pathfinder/, list());
  expect(router.currentRoute.value.path).toBe('/agents/agent/scout');
  expect(textIn(field('Instructions'))).toBe('Look first.');
  expect(control('Model').textContent).toContain('Other providers');
  await press('Model');
  expect(control('The model of the task')).toBeTruthy();
  await press(/^Cursor/);
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ slug: 'scout', model: 'cursor', harness: '', capabilities: ['workspace.read'], prompt_tmpl: 'Look first.' });
});

test('an agent that only reads can be allowed to change files', async () => {
  const { server } = await open('/agents/agent/scout');
  expect(control('Only reads').getAttribute('aria-pressed')).toBe('true');
  await press('Changes files');
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ capabilities: ['workspace.write'] });
});

test('a built-in agent is only shown, and a copy of it can be changed', async () => {
  const { server, router } = await open('/agents/agent/impl');
  expect(() => field('Name')).toThrow();
  await press('Make a copy');
  expect(heading()).toBe('Implementation (copy)');
  await press('Save');
  expect(server.sent('POST /api/agents')[0]).toMatchObject({ slug: 'implementation-copy', capabilities: ['workspace.write', 'board.context'] });
  expect(router.currentRoute.value.path).toBe('/agents/agent/implementation-copy');
});

test('an agent that a workflow uses is not deleted', async () => {
  await open('/agents/agent/scout', { 'DELETE /api/agents/spare': new Refusal(409, 'A workflow uses this agent.', 'agent_in_use', { flows: ['Nightly', 'Weekly'] }) });
  expect(wordsOf([...document.querySelectorAll('section')].find((s) => s.textContent!.startsWith('Used in'))!)).toContain('Review twice, Team');
  await press('More for the agent');
  expect(control(/^Delete/, menu()).getAttribute('aria-disabled')).toBe('true');
  await press(/^Spare/, list());
  await press('More for the agent');
  await press('Delete', menu());
  await answer(true);
  expect(alerts()[0]).toBe('The agent was not deleted. It is used by “Nightly” and “Weekly”. Take it out there first.');
});

test('an agent is drafted from what it should be good at, and nothing is saved before the person has looked', async () => {
  const { server, router } = await open('/agents/new/agent', {
    'POST /agents/draft': { title: 'Edge finder', description: 'Finds missing input checks', prompt_tmpl: 'Look for input.', capabilities: ['workspace.read'] },
  });
  await fill(field('What it should be good at'), 'finds missing checks');
  await press('Write it for me');
  expect(server.sent('POST /agents/draft')).toEqual([{ purpose: 'finds missing checks' }]);
  expect(heading()).toBe('Edge finder');
  expect(control('Only reads').getAttribute('aria-pressed')).toBe('true');
  expect(server.sent('POST /api/agents')).toHaveLength(0);
  await fill(field('Instructions'), 'Look for input that nobody checks.');
  await press('Save');
  expect(server.sent('POST /api/agents')[0]).toMatchObject({ slug: 'edge-finder', prompt_tmpl: 'Look for input that nobody checks.', capabilities: ['workspace.read'] });
  expect(router.currentRoute.value.path).toBe('/agents/agent/edge-finder');
});

test('when no draft came, the reason is said and the words stay', async () => {
  await open('/agents/new/agent', { 'POST /agents/draft': new Refusal(502, 'The agent was not drafted.', 'agent_not_drafted', { problem: 'no_agent' }) });
  await fill(field('What it should be good at'), 'finds missing checks');
  await press('Write it for me');
  expect(alerts()[0]).toBe('The agent was not written. The model for this is not ready. Choose another one in Settings > Models.');
  await press('Fill it in myself');
  expect(textIn(field('Instructions'))).toBe('finds missing checks');
});

test('it asks before the page is left with an agent that is not saved', async () => {
  const { router } = await open('/agents/new/agent');
  await press('Fill it in myself');
  await fill(field('Name'), 'Half an agent');
  const leaving = router.push('/board');
  await settle();
  await answer(false);
  await leaving;
  expect(router.currentRoute.value.path).toBe('/agents/new/agent');
  expect(heading()).toBe('Half an agent');
});
