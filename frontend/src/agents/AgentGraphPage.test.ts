import { beforeEach, expect, test } from 'vitest';
import { settingsWith } from '../../tests/models';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textIn } from '../../tests/page';
import { aTask } from '../../tests/task';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import AgentGraphPage from './AgentGraphPage.vue';

const agent = (slug: string, title: string, over = {}) => ({ slug, title, multiturn: false, builtin: false, ...over });
const AGENTS = [
  agent('impl', 'Implementation', { builtin: true, capabilities: ['workspace.write', 'board.context'], multiturn: true }),
  agent('scout', 'Pathfinder', { description: 'Finds the places to change', harness: 'opencode', capabilities: ['workspace.read'] }),
  agent('critic', 'Careful critic'),
  agent('spare', 'Spare'),
];
const step = (agent_slug: string, agent_name: string, over = {}) => ({ agent_slug, agent_name, ...over });
const IMPLEMENT = { slug: 'implement', name: 'Implement', builtin: true, steps: [step('impl', 'Implementation')] };
const REVIEW = {
  slug: 'review-twice', name: 'Review twice', builtin: false, description: 'Two looks at it',
  steps: [step('scout', 'Pathfinder'), step('impl', 'Implementation', { input_from: 'scout', optional: true }), step('critic', 'Careful critic', { run_in_parallel_with: ['impl'] })],
};
const TEAM = { slug: 'team', name: 'Team', builtin: false, agentic: true, dynamic: true, topology: 'mesh', max_handoff_depth: 4, steps: [step('impl', 'Implementation'), step('scout', 'Pathfinder')] };

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});

async function open(at = '/agent-graph', answers: Parameters<typeof serve>[0] = {}) {
  const server = serve({
    'GET /api/agents': AGENTS, 'GET /api/flows': [IMPLEMENT, REVIEW, TEAM], 'GET /api/definitions/problems': [], 'GET /tasks': [],
    'GET /api/agents/impl': AGENTS[0], 'GET /api/agents/scout': { ...AGENTS[1], prompt_tmpl: 'Look first.' }, 'GET /api/agents/spare': AGENTS[3],
    'POST /api/flows': {}, 'PUT /api/flows/review-twice': {}, 'PUT /api/flows/team': {}, 'DELETE /api/flows/review-twice': null,
    'POST /api/agents': {}, 'PUT /api/agents/scout': {}, 'DELETE /api/agents/spare': null, ...answers,
  });
  return { ...await show(AgentGraphPage, { pinia, at }), server };
}
const text = () => document.body.textContent!.replace(/\s+/g, ' ');
async function answer(yes: boolean) {
  const dialog = useDialogStore();
  expect(dialog.active).not.toBeNull();
  const { message } = dialog.active!;
  if (yes) dialog.accept();
  else dialog.dismiss();
  await settle();
  return message;
}

test('agents and fleets are listed by what they are called', async () => {
  await open();
  for (const name of ['Implementation', 'Pathfinder', 'Careful critic', 'Review twice']) expect(text()).toContain(name);
  expect(text()).toContain('Other providers');
  expect(text()).not.toMatch(/review-twice|\bimpl\b|\bscout\b|opencode/);
  await fill(field('Search agents'), 'places');
  expect(document.querySelector('[aria-labelledby="agents-title"]')!.textContent).not.toContain('Careful critic');
  await fill(field('Search agents'), 'zebra');
  expect(text()).toContain('No agent has “zebra” in its name or description.');
});

test('a list that could not be loaded is not called empty', async () => {
  await open('/agent-graph', { 'GET /api/agents': new Refusal(500, 'The disk is full.') });
  expect(alerts()[0]).toContain('The agents and fleets could not be loaded. The disk is full.');
  expect(text()).not.toMatch(/There are no|No agents/);
});

test('files that could not be used are named with the reason', async () => {
  await open('/agent-graph', { 'GET /api/definitions/problems': [{ kind: 'flow', file: 'nightly.yaml', reason: 'line 3: did not find expected key' }] });
  expect(alerts()[0]).toContain('1 file could not be used');
  expect(alerts()[0]).toContain('Fleet nightly.yaml line 3: did not find expected key');
});

test('the fleet that is shown is in the address', async () => {
  const { router } = await open('/agent-graph?fleet=team');
  expect(control(/^Team/).getAttribute('aria-current')).toBe('true');
  expect(text()).toContain('up to 4 times in a row. The task then waits for your review.');
  expect(text()).toContain('The agents run inside Wallfacer');
  await press(/^Review twice/);
  expect(router.currentRoute.value.query.fleet).toBe('review-twice');
  expect(text()).toContain('those side by side at the same time');
  expect(text()).toContain('waits for your review');
});

test('a fleet that is gone is said to be gone', async () => {
  await open('/agent-graph?fleet=gone');
  expect(text()).toContain('There is no such fleet any more.');
});

test('a fleet that names a missing agent says so and cannot be saved with it', async () => {
  await open('/agent-graph?fleet=review-twice', {
    'GET /api/flows': [{ ...REVIEW, steps: [step('scout', 'Pathfinder'), step('lost', '')] }], 'GET /api/agents': AGENTS,
  });
  expect(alerts()[0]).toContain('This fleet names an agent that does not exist: “lost”.');
  await press('Edit');
  await fill(field('Name'), 'Better');
  expect(control('Save')).toHaveProperty('disabled', true);
  expect(text()).toContain('There is no agent “lost” any more.');
  await press('Remove lost');
  expect(control('Save')).toHaveProperty('disabled', false);
});

test('saving a fleet keeps what each step gets and what runs beside it', async () => {
  const { server } = await open('/agent-graph?fleet=review-twice');
  await press('Edit');
  await fill(field('Description'), 'Two looks');
  await press('Save');
  const [body] = server.sent('PUT /api/flows/review-twice') as { description: string; steps: unknown[] }[];
  expect(body.description).toBe('Two looks');
  expect(body.steps).toEqual([
    { agent_slug: 'scout', optional: false, input_from: '', run_in_parallel_with: [] },
    { agent_slug: 'impl', optional: true, input_from: 'scout', run_in_parallel_with: ['critic'] },
    { agent_slug: 'critic', optional: false, input_from: '', run_in_parallel_with: ['impl'] },
  ]);
  expect(control('Edit')).toBeTruthy();
});

test('a fleet goes back to a fixed order for good', async () => {
  const { server } = await open('/agent-graph?fleet=team');
  await press('Edit');
  await press('How the agents share the work');
  await press(/^In a fixed order/);
  await press('Save');
  expect(server.sent('PUT /api/flows/team')[0]).toMatchObject({ agentic: false, dynamic: false });
});

test('a fixed order that still runs inside Wallfacer says so and is mended by saving it', async () => {
  const { server } = await open('/agent-graph?fleet=team', { 'GET /api/flows': [{ ...TEAM, dynamic: false }] });
  expect(text()).toContain('but not search the web. Edit and save it');
  await press('Edit');
  await press('Save');
  expect(server.sent('PUT /api/flows/team')[0]).toMatchObject({ agentic: false, dynamic: false });
});

test('a new fleet is put together from agents and saved under a short name', async () => {
  const { server, router } = await open();
  await press('New fleet');
  expect(control('Add the fleet')).toHaveProperty('disabled', true);
  await fill(field('Name'), 'Scout first');
  await press('Add an agent');
  await press(/^Pathfinder/, document.querySelector('[role="menu"]')!);
  await press('Add an agent');
  await press(/^Careful critic/, document.querySelector('[role="menu"]')!);
  await press('Move Careful critic up');
  await press('Add the fleet');
  expect(server.sent('POST /api/flows')[0]).toMatchObject({ slug: 'scout-first', name: 'Scout first', steps: [{ agent_slug: 'critic' }, { agent_slug: 'scout' }] });
  expect(router.currentRoute.value.query.fleet).toBe('scout-first');
});

test('a fleet that the server refuses stays in the editor with the reason', async () => {
  await open('/agent-graph', { 'POST /api/flows': new Refusal(409, 'There is already a file for this fleet, and it cannot be read.', 'flow_file_taken') });
  await press('Make a copy');
  expect(textIn(field('Name'))).toBe('Implement (copy)');
  expect(textIn(field('Short name'))).toBe('implement-copy');
  await press('Add the fleet');
  expect(alerts()[0]).toContain('The fleet was not saved. There is already a file for this fleet');
  expect(textIn(field('Name'))).toBe('Implement (copy)');
});

test('a fleet that is being edited is not lost without a question', async () => {
  const { router } = await open('/agent-graph?fleet=review-twice');
  await press('Edit');
  await fill(field('Name'), 'Review three times');
  void router.push('/board');
  await settle();
  expect(await answer(false)).toBe('What you changed in this fleet is lost.');
  expect(router.currentRoute.value.path).toBe('/agent-graph');
  await press(/^Team/);
  await answer(false);
  expect(textIn(field('Name'))).toBe('Review three times');
  await press('Cancel');
  await answer(true);
  expect(control('Edit')).toBeTruthy();
});

test('a fleet is deleted after a question, and a built-in one cannot be', async () => {
  const { server } = await open('/agent-graph?fleet=implement');
  expect(() => control('Delete the fleet')).toThrow();
  await press(/^Review twice/);
  await press('Delete the fleet');
  expect(await answer(true)).toContain('run with the built-in fleet');
  expect(server.sent('DELETE /api/flows/review-twice')).toHaveLength(1);
});

test('an agent opens with one press, and gets another model in the place of the program in its file', async () => {
  const { server } = await open();
  await press(/^Pathfinder/);
  expect(textIn(field('Prompt'))).toBe('Look first.');
  expect(control('Model').textContent).toContain('Other providers');
  await press('Model');
  expect(control('The model of the task')).toBeTruthy();
  await press(/^Cursor/);
  await press('Save');
  expect(server.sent('PUT /api/agents/scout')[0]).toMatchObject({ slug: 'scout', model: 'cursor', harness: '', capabilities: ['workspace.read'], prompt_tmpl: 'Look first.' });
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

test('a built-in agent is only shown, and a copy of it can be changed', async () => {
  const { server } = await open();
  await press(/^Implementation\s*Built in/);
  expect(document.querySelector('[role="dialog"] input')).toBeNull();
  await press('Make a copy', document.querySelector('[role="dialog"]')!);
  expect(textIn(field('Name'))).toBe('Implementation (copy)');
  await press('Add the agent');
  expect(server.sent('POST /api/agents')[0]).toMatchObject({ slug: 'implementation-copy', capabilities: ['workspace.write', 'board.context'] });
});

test('an agent that a fleet uses names the fleets instead of being deleted', async () => {
  await open('/agent-graph', { 'DELETE /api/agents/spare': new Refusal(409, 'A fleet uses this agent.', 'agent_in_use', { flows: ['Nightly', 'Weekly'] }) });
  await press(/^Pathfinder/);
  expect(text()).toContain('Used by “Review twice” and “Team”.');
  expect(control('Delete')).toHaveProperty('disabled', true);
  await press('Cancel');
  await press(/^Spare/);
  await press('Delete');
  await answer(true);
  expect(alerts()[0]).toBe('The agent was not deleted. It is used by “Nightly” and “Weekly”. Remove it from there first.');
});

test('a changed agent is not closed without a question', async () => {
  await open();
  await press(/^Pathfinder/);
  await fill(field('Prompt'), 'Look twice.');
  await press('Cancel');
  await answer(false);
  expect(textIn(field('Prompt'))).toBe('Look twice.');
});

test('a run is shown on the drawing, with the name of its task', async () => {
  useTaskStore().replace([aTask({ id: 'run-1', title: '', prompt: 'Mend the login\nand more', status: 'done', flow_id: 'team', trace: { nodes: [], edges: [] } as never })]);
  await open('/agent-graph?fleet=team', {
    'GET /tasks/run-1/trace': { nodes: [{ id: 'x/impl', name: 'impl', role: '', status: 'done' }, { id: 'x/scout', name: 'scout', role: '', status: 'failed' }], edges: [] },
  });
  await press('Show a run');
  await press(/^Mend the login/);
  const drawing = document.querySelector('[aria-label="Drawing of the fleet"]')!;
  expect(control(/^Implementation/, drawing).textContent).toContain('Done');
  expect(control(/^Pathfinder/, drawing).textContent).toContain('Failed');
});

test('it asks before the page is left with an agent that is not saved', async () => {
  const { router } = await open();
  await press('New agent');
  await fill(field('Name'), 'Half an agent');
  const leaving = router.push('/board');
  await settle();
  await answer(false);
  await leaving;
  expect(router.currentRoute.value.path).toBe('/agent-graph');
  expect(textIn(field('Name'))).toBe('Half an agent');
});
