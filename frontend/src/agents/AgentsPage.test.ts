import { beforeEach, expect, test } from 'vitest';
import { settingsWith } from '../../tests/models';
import { alerts, connection, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, wordsOf, type Answers } from '../../tests/page';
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
const overview = () => document.querySelector('main[aria-label="Agents and workflows"]')!;
const section = (name: string) => document.querySelector(`section[aria-label="${name}"]`)!;
const cardsOf = (name: string) => [...section(name).querySelectorAll('h3')].map(wordsOf);
/** Back to all of them, and on to one. */
async function goTo(name: RegExp) {
  await press('All agents');
  if (document.querySelector('main[aria-label="Agents and workflows"]')) await press(name, overview());
}
const drawing = () => document.querySelector('[aria-label="Workflow"]')!;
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

/** What a press opens, in this part of the page. */
const linksOf = (name: string) => [...section(name).querySelectorAll('li a')].map(wordsOf);

test('all workflows and the agents of the person are there, and the agents that come with Wallfacer are not', async () => {
  await open();
  expect(cardsOf('Workflows')).toEqual(['Implement', 'Review twice', 'Team']);
  expect(linksOf('Agents')).toEqual(['Pathfinder', 'Careful critic', 'Spare']);
  expect(text()).not.toMatch(/review-twice|\bimpl\b|\bscout\b|opencode/);
});

test('a card says who works in the workflow and who can send the work back', async () => {
  await open('/agents', { 'GET /api/flows': [REVIEW, TEAM, { ...REVIEW, slug: 'judged', steps: [step('impl', 'Implementation'), step('critic', 'Careful critic', { back_to: 'impl', at_most: 3 })] }] });
  expect([...section('Workflows').querySelectorAll('svg[role="img"].flow')].map((d) => d.getAttribute('aria-label'))).toEqual([
    'Pathfinder, then Implementation and Careful critic',
    'Implementation, Pathfinder hand work to each other',
    'Implementation, then Careful critic. Careful critic can send the work back',
  ]);
});

test('a card makes its workflow the one for new tasks', async () => {
  const { server } = await open('/agents', { 'PUT /api/workspaces/w1': {}, 'GET /api/workspaces': { workspaces: [] } });
  expect(section('Workflows').textContent).toContain('Default');
  expect(() => control('Use “Implement”')).toThrow();
  await press('Use “Review twice”');
  expect(server.sent('PUT /api/workspaces/w1')).toEqual([{ workflow: 'review-twice' }]);
});

test('a card counts the runs and says how they ended', async () => {
  useTaskStore().replace([
    aTask({ id: 'r1', status: 'done', flow_id: 'team', steps: [{ agent: 'scout', turn: 1, outcome: 'not_passed' }, { agent: 'scout', turn: 2, outcome: 'done' }] }),
    aTask({ id: 'r2', status: 'failed', flow_id: 'team', steps: [{ agent: 'impl', turn: 1, outcome: 'failed' }] }),
    aTask({ id: 'r3', status: 'backlog', flow_id: 'team', steps: [] }),
  ]);
  await open();
  const card = (of: string, name: RegExp) => control(name, section(of)).closest('li')!;
  expect(wordsOf(card('Workflows', /^Team/))).toContain('2 runs');
  expect(card('Workflows', /^Team/).querySelector('.runs')!.getAttribute('aria-label')).toBe('The last 2 runs: 1 done, 1 failed');
  // The last thing that it did in the task counts.
  expect(card('Agents', /^Pathfinder/).querySelector('.runs')!.getAttribute('aria-label')).toBe('The last 1 run: 1 done');
  expect(wordsOf(card('Agents', /^Spare/))).not.toContain('run');
});

test('the page of an agent has its runs alone and in workflows, as many as the list counts', async () => {
  useTaskStore().replace([
    aTask({ id: 'r1', title: 'In a workflow', status: 'done', flow_id: 'review-twice', steps: [{ agent: 'scout', turn: 1, outcome: 'done' }, { agent: 'impl', turn: 2, outcome: 'done' }] }),
    aTask({ id: 'r2', title: 'Alone', status: 'waiting', flow_id: 'agent/scout', steps: [{ agent: 'scout', turn: 1, outcome: 'done' }] }),
    aTask({ id: 'r3', title: 'Of others', status: 'done', flow_id: 'team', steps: [{ agent: 'critic', turn: 1, outcome: 'done' }] }),
  ]);
  const { router } = await open();
  const runs = () => [...section('Runs').querySelectorAll('.runs__name')].map(wordsOf).sort();
  expect(control(/^Pathfinder/, section('Agents')).closest('li')!.querySelector('.runs')!.getAttribute('aria-label')).toBe('The last 2 runs: 2 done');
  await router.push('/agents/agent/scout');
  await settle();
  expect(runs()).toEqual(['Alone', 'In a workflow']);
  // One that comes with Wallfacer too.
  await router.push('/agents/agent/impl');
  await settle();
  expect(runs()).toEqual(['In a workflow']);
});

test('a template opens as a whole agent, and nothing is saved before the person does it', async () => {
  const { server, router } = await open();
  await press(/^Bug hunter/, section('Templates'));
  expect(heading()).toBe('Bug hunter');
  expect(control('Read-only').getAttribute('aria-pressed')).toBe('true');
  expect(textIn(field('Instructions')).length).toBeGreaterThan(400);
  expect(server.sent('POST /api/agents')).toHaveLength(0);
  await press('Save');
  expect(server.sent('POST /api/agents')[0]).toMatchObject({ slug: 'bug-hunter', icon: 'bug', capabilities: ['workspace.read'] });
  expect(router.currentRoute.value.path).toBe('/agents/agent/bug-hunter');
});

test('an agent without files has who can still read them named, by the model that it has', async () => {
  await open('/agents/agent/spare');
  const readers = () => document.querySelector('.agent__reads')?.textContent;
  expect(readers()).toBe('Cursor and Other providers can still read files');
  await press('Read-only');
  expect(readers()).toBeUndefined();
  await press('None');
  await press(/^Model/);
  await press(/^Opus/);
  expect(readers()).toBeUndefined();
});

test('a template, a copy and an empty form are left without a question until something is changed', async () => {
  const { router } = await open();
  await press(/^Bug hunter/, section('Templates'));
  expect(control('Save')).toHaveProperty('disabled', false);
  await press('All agents');
  expect(useDialogStore().active).toBeNull();
  await press(/^Pathfinder/, section('Agents'));
  await press('More actions');
  await press('Duplicate', menu());
  expect(control('Save')).toHaveProperty('disabled', false);
  await press('All agents');
  expect(useDialogStore().active).toBeNull();
  await press('New agent');
  await press('Blank agent');
  await press('All agents');
  expect(router.currentRoute.value.path).toBe('/agents');

  await press(/^Bug hunter/, section('Templates'));
  await fill(field('Name'), 'Bug finder');
  await press('All agents');
  await answer(false);
  expect(heading()).toBe('Bug finder');
});

test('what was written for a new agent is not left without a question', async () => {
  await open('/agents/new/agent', { 'POST /agents/draft': { title: 'Edge finder', description: '', prompt_tmpl: 'Look for input.' } });
  await fill(field('Purpose'), 'finds missing checks');
  await press('Generate');
  await press('All agents');
  expect(await answer(true)).toBe('This new agent will be lost.');
  await press('New agent');
  await fill(field('Purpose'), 'finds missing checks');
  await press('Blank agent');
  await press('All agents');
  await answer(false);
  expect(textIn(field('Instructions'))).toBe('finds missing checks');
});

test('a copy of a workflow can be saved as it is', async () => {
  const { server } = await open('/agents/workflow/implement');
  await press('Duplicate');
  await press('Save');
  expect(server.sent('POST /api/flows')[0]).toMatchObject({ name: 'Implement (copy)' });
});

test('an agent that may not change files has a word for it', async () => {
  await open('/agents', { 'GET /api/agents': [...AGENTS, agent('writer', 'Writer', { capabilities: ['workspace.write'] })] });
  const row = (name: RegExp) => wordsOf(control(name, section('Agents')).closest('li')!);
  expect(row(/^Pathfinder/)).toContain('Read-only');
  expect(row(/^Spare/)).toContain('No files');
  expect(row(/^Writer/)).toBe('Writer');
});

test('a template that was used is not offered again', async () => {
  await open('/agents', { 'GET /api/agents': [...AGENTS, agent('bug-hunter', 'Bug hunter')] });
  expect(linksOf('Templates').join()).not.toContain('Bug hunter');
  expect(linksOf('Templates')).toContain('Reviewer Reviews code changes');
});

test('without agents of their own a person sees where to begin', async () => {
  const { router } = await open('/agents', { 'GET /api/agents': [AGENTS[0]] });
  expect(wordsOf(section('Agents'))).toContain('No agents yet');
  await press('New agent');
  expect(router.currentRoute.value.path).toBe('/agents/new/agent');
});

test('the icon of an agent is chosen in its form', async () => {
  const { server } = await open('/agents/agent/scout');
  await press('Icon');
  expect(control('First letter of the name').getAttribute('aria-pressed')).toBe('true');
  await press('Magnifier');
  expect(document.querySelector('[aria-label="Icons"]')).toBeNull();
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ icon: 'search' });
});

test('a list that could not be loaded is not called empty', async () => {
  await open('/agents', { 'GET /api/agents': new Refusal(500, 'The disk is full.') });
  expect(alerts()[0]).toContain('The agents and workflows could not be loaded. The disk is full.');
});

test('that the files could not be checked is told only beside the list', async () => {
  let list: Agent[] | Refusal = new Refusal(500, 'The disk is full.');
  await open('/agents', { 'GET /api/definitions/problems': new Refusal(500, 'It broke.'), 'GET /api/agents': () => list });
  expect(alerts()).toEqual([expect.stringContaining('The disk is full.')]);
  list = AGENTS;
  await press('Retry');
  expect(alerts()).toEqual([expect.stringContaining('The agent files could not be checked. It broke.')]);
  await connection('away');
  expect(alerts()).toEqual([]);
  await connection('back');
});

test('files that could not be used are named with the reason', async () => {
  await open('/agents', { 'GET /api/definitions/problems': [{ kind: 'flow', file: 'nightly.yaml', reason: 'line 3: did not find expected key' }] });
  expect(alerts()[0]).toContain('1 file could not be loaded');
  expect(alerts()[0]).toContain('Workflow nightly.yaml line 3: did not find expected key');
});

test('a card opens its workflow, and the way back leads to all of them', async () => {
  const { router } = await open('/agents');
  await press(/^Review twice/, overview());
  expect(router.currentRoute.value.path).toBe('/agents/workflow/review-twice');
  expect(heading()).toBe('Review twice');
  await goTo(/^Team/);
  expect(control('Order').textContent).toContain('Handoffs');
  expect(textIn(field('Limit'))).toBe('4');
});

test('what is gone is said to be gone', async () => {
  await open('/agents/workflow/gone');
  expect(text()).toContain('Workflow not found');
});

test('a workflow with a missing agent says so and cannot be saved with it', async () => {
  await open('/agents/workflow/review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('lost', '')] }] });
  expect(control(/^lost/, drawing()).textContent).toContain('Agent not found');
  await fill(field('Name'), 'Better');
  expect(control('Save').title).toContain('The agent “lost” no longer exists.');
  expect(control('Save')).toHaveProperty('disabled', true);
  await press(/^lost/, drawing());
  await press('Remove');
  expect(control('Save')).toHaveProperty('disabled', false);
});

test('saving a workflow keeps what each step gets and what runs beside it', async () => {
  const { server } = await open('/agents/workflow/review-twice');
  expect(control('Save')).toHaveProperty('disabled', true);
  await fill(field('Description'), 'Two looks');
  await press('Save');
  const [body] = server.sent('PUT /api/flows/review-twice') as { description: string; steps: unknown[] }[];
  expect(body.description).toBe('Two looks');
  expect(body.steps).toEqual([
    { agent_slug: 'scout', optional: false, input_from: '', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: [] },
    { agent_slug: 'impl', optional: true, input_from: 'scout', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: ['critic'] },
    { agent_slug: 'critic', optional: false, input_from: '', task_only: false, back_to: '', at_most: 0, run_in_parallel_with: ['impl'] },
  ]);
  expect(control('Save')).toHaveProperty('disabled', true);
});

test('an agent can judge the work and send it back', async () => {
  const { server } = await open('/agents/workflow/review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('impl', 'Implementation'), step('critic', 'Careful critic')] }] });
  await press(/^Careful critic/, drawing());
  await press('Send back');
  expect(control('Send back to').textContent).toContain('Implementation');
  await fill(field('Rounds'), '2');
  expect(drawing().textContent).toContain('max 2 rounds');
  expect(control(/^Careful critic/, drawing()).textContent).toContain('Checks the work');
  await press('Save');
  expect((server.sent('PUT /api/flows/review-twice')[0] as { steps: unknown[] }).steps[2]).toMatchObject({ agent_slug: 'critic', back_to: 'impl', at_most: 2 });
});

test('an agent that judges the work ends the run when it fails', async () => {
  const { server } = await open('/agents/workflow/review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('critic', 'Careful critic', { optional: true })] }] });
  await press(/^Careful critic/, drawing());
  expect(control('Optional').getAttribute('aria-checked')).toBe('true');
  await press('Send back');
  expect(() => control('Optional')).toThrow();
  await press('Save');
  expect((server.sent('PUT /api/flows/review-twice')[0] as { steps: unknown[] }).steps[1]).toMatchObject({ back_to: 'scout', optional: false });
  await press('Send back');
  expect(control('Optional').getAttribute('aria-checked')).toBe('false');
});

test('an agent gets the task with all answers, with one of them, or alone', async () => {
  const { server } = await open('/agents/workflow/review-twice', { 'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('impl', 'Implementation'), step('critic', 'Careful critic', { task_only: true })] }] });
  const saved = () => (server.sent('PUT /api/flows/review-twice').at(-1) as { steps: unknown[] }).steps[2];
  await press(/^Careful critic/, drawing());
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
  await press(/^Pathfinder/, drawing());
  for (const name of ['Input', /^Parallel with/, 'Send back']) expect(() => control(name)).toThrow();
});

test('a workflow goes back to a fixed order for good', async () => {
  const { server } = await open('/agents/workflow/team');
  await press('Order');
  await press('Sequence');
  await press('Save');
  expect(server.sent('PUT /api/flows/team')[0]).toMatchObject({ dynamic: false });
});

test('a new workflow is put together on the drawing and saved under a short name', async () => {
  const { server, router } = await open();
  await press('New workflow');
  expect(control('Save').title).toBe('Enter a name.');
  await fill(field('Name'), 'Scout first');
  expect(wordsOf(drawing())).toContain('Add agent');
  await press('Add agent', drawing());
  await press(/^Pathfinder/, menu());
  // Before the first one.
  await press('Add agent', drawing());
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
  expect(control('Move earlier')).toHaveProperty('disabled', true);
  await press('Move later');
  await press('Save');
  expect(names(server.sent('PUT /api/flows/review-twice')[0])).toEqual(['impl', 'critic', 'scout']);
});

test('a copy that the server refuses stays with the reason', async () => {
  await open('/agents/workflow/implement', { 'POST /api/flows': new Refusal(409, 'There is already a file for this workflow, and it cannot be read.', 'flow_file_taken') });
  await press('Duplicate');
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
  expect(await answer(false)).toBe('Your changes to this workflow will be lost.');
  expect(router.currentRoute.value.path).toBe('/agents/workflow/review-twice');
  await goTo(/^Team/);
  await answer(false);
  expect(heading()).toBe('Review three times');
  await press('All agents');
  await answer(true);
  expect(cardsOf('Workflows')).toContain('Review twice');
});

test('a workflow is deleted after a question, and a built-in one cannot be', async () => {
  const { server, router } = await open('/agents/workflow/implement');
  await press('More actions');
  expect(() => control('Delete', menu())).toThrow();
  await goTo(/^Review twice/);
  await press('More actions');
  await press('Delete', menu());
  expect(await answer(true)).toContain('will run with a single agent');
  expect(server.sent('DELETE /api/flows/review-twice')).toHaveLength(1);
  expect(router.currentRoute.value.path).toBe('/agents');
});

test('a workflow becomes the one for new tasks', async () => {
  const { server } = await open('/agents/workflow/review-twice', { 'PUT /api/workspaces/w1': {}, 'GET /api/workspaces': { workspaces: [] } });
  await press('More actions');
  await press('Default', menu());
  expect(server.sent('PUT /api/workspaces/w1')).toEqual([{ workflow: 'review-twice' }]);
});

test('a workflow is tried with a task that starts at once', async () => {
  const { server, router } = await open('/agents/workflow/review-twice', { 'POST /tasks': aTask({ id: 'run-1', flow_id: 'review-twice', status: 'in_progress' }) });
  await press('Try');
  expect(control('Start')).toHaveProperty('disabled', true);
  await fill(field('Prompt'), 'Mend the login');
  await press('Start');
  expect(server.sent('POST /tasks')[0]).toMatchObject({ prompt: 'Mend the login', flow: 'review-twice', start: true });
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
  await press(/^Done\s*Mend the login/);
  expect(control(/^Implementation/, drawing()).textContent).toMatch(/Done.*\$0\.25/);
  expect(control(/^Pathfinder/, drawing()).textContent).toContain('Not passed');
  await press(/^Done\s*Mend the login/);
  expect(drawing().textContent).not.toContain('Done');
  expect(drawing().querySelectorAll('.mark-tile')).toHaveLength(2);
});

test('an agent has a page, and gets another model in the place of the program in its file', async () => {
  const { server, router } = await open();
  await press(/^Pathfinder/, overview());
  expect(router.currentRoute.value.path).toBe('/agents/agent/scout');
  expect(textIn(field('Instructions'))).toBe('Look first.');
  expect(control(/^Model:/).title).toContain('Other providers');
  await press(/^Model:/);
  expect(control('Same as the task')).toBeTruthy();
  await press(/^Cursor/);
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ slug: 'scout', model: 'cursor', harness: '', capabilities: ['workspace.read'], prompt_tmpl: 'Look first.' });
});

test('an agent that only reads can be allowed to change files', async () => {
  const { server } = await open('/agents/agent/scout');
  expect(control('Read-only').getAttribute('aria-pressed')).toBe('true');
  await press('Write');
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ capabilities: ['workspace.write'] });
});

test('a built-in agent is only shown, and a copy of it can be changed', async () => {
  const { server, router } = await open('/agents/agent/impl');
  expect(() => field('Name')).toThrow();
  await press('Duplicate');
  expect(heading()).toBe('Implementation (copy)');
  await press('Save');
  expect(server.sent('POST /api/agents')[0]).toMatchObject({ slug: 'implementation-copy', capabilities: ['workspace.write', 'board.context'] });
  expect(router.currentRoute.value.path).toBe('/agents/agent/implementation-copy');
});

test('an agent that a workflow uses is not deleted', async () => {
  await open('/agents/agent/scout', { 'DELETE /api/agents/spare': new Refusal(409, 'A workflow uses this agent.', 'agent_in_use', { flows: ['Nightly', 'Weekly'] }) });
  expect(wordsOf([...document.querySelectorAll('section')].find((s) => s.textContent!.startsWith('Workflows'))!)).toContain('Review twice, Team');
  await press('More actions');
  expect(control(/^Delete/, menu()).getAttribute('aria-disabled')).toBe('true');
  await goTo(/^Spare/);
  await press('More actions');
  await press('Delete', menu());
  await answer(true);
  expect(alerts()[0]).toBe('The agent was not deleted. It is used by “Nightly” and “Weekly”. Remove it there first.');
});

test('an agent is drafted from what it should be good at, and nothing is saved before the person has looked', async () => {
  const { server, router } = await open('/agents/new/agent', {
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
  expect(router.currentRoute.value.path).toBe('/agents/agent/edge-finder');
});

test('when no draft came, the reason is said and the words stay', async () => {
  await open('/agents/new/agent', { 'POST /agents/draft': new Refusal(502, 'The agent was not drafted.', 'agent_not_drafted', { problem: 'no_agent' }) });
  await fill(field('Purpose'), 'finds missing checks');
  await press('Generate');
  expect(alerts()[0]).toBe('The agent was not generated. The model is not connected. Choose another one in Settings › Models.');
  await press('Blank agent');
  expect(textIn(field('Instructions'))).toBe('finds missing checks');
});

test('it asks before the page is left with an agent that is not saved', async () => {
  const { router } = await open('/agents/new/agent');
  await press('Blank agent');
  await fill(field('Name'), 'Half an agent');
  const leaving = router.push('/board');
  await settle();
  await answer(false);
  await leaving;
  expect(router.currentRoute.value.path).toBe('/agents/new/agent');
  expect(heading()).toBe('Half an agent');
});
