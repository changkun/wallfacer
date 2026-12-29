// What is wrong with the released app, as a person sees it on the page Shipping.
import { getActivePinia } from 'pinia';
import { afterEach, expect, test, vi } from 'vitest';
import { useWaitingErrors } from './waiting';
import type { ErrorNote, Source, State } from './production';
import { alerts, control, field, fill, openWorkspace, press, Refusal, settle, textIn, together, windowIs, wordsOf, type Answers, type Said } from '../../tests/page';
import { atFoot, fieldAtFoot } from '../../tests/foot';
import { joined } from '../../tests/organizations';
import { showSettings } from '../../tests/settings';
import { aPage, minutesAgo, openShipping, pressLine } from '../../tests/shipping';

afterEach(() => { vi.useRealTimers(); });

const sentry: Source = { id: 's1', kind: 'sentry', organization: 'acme', since: minutesAgo(5000) };
const address: Source = { id: 'a1', kind: 'address', address: 'https://tally.example/', since: minutesAgo(5000) };
const command: Source = { id: 'c1', kind: 'command', command: './errors.sh', folder: '/code/tally', since: minutesAgo(5000) };

const anError = (over: Omit<Partial<ErrorNote>, 'fault'> & { fault?: Partial<ErrorNote['fault']> } = {}): ErrorNote => ({
  source: 's1', since: { repository: '', tag: 'v0.8.0', landing: '' }, tasks: [], likely: false, repair: null, aside: false, ...over,
  fault: { id: '71', title: 'TypeError: total is undefined', at: ['report.js:12'], count: 12, people: 5, first: minutesAgo(180), last: minutesAgo(4), release: 'v0.8.0', url: 'https://acme.sentry.example/71', ...over.fault },
});
const report = { id: 't1', title: 'Weekly report' };
const at = (over: Partial<State> = {}): State => ({ sources: [{ source: sentry, known_at: minutesAgo(1), said: '' }], errors: [], older: [], ...over });
/** Opens the page. What the server says of production from then on can be changed. */
async function open<Call extends string>(state: State, answers?: Answers<Call>) {
  const says = { state };
  const server = await openShipping(aPage(), together({ 'GET /production': () => says.state, 'GET /api/organizations': joined([]), 'GET /hooks': { files: [] } }, answers));
  return { ...server, says };
}
/** What stands in a part of the page, by its name. */
function on(part: string): string {
  const found = [...document.querySelectorAll('section, [aria-label]')].find((el) => el.getAttribute('aria-label') === part);
  if (!found) throw new Error(`there is no ${part}`);
  return wordsOf(found);
}
const production = () => press('Errors');
/** Goes to the page of the settings that the link Setup leads to. */
async function settings() {
  document.body.innerHTML = '';
  await showSettings(getActivePinia()!, 'shipping');
}
/** The names of the buttons that can be seen. */
const buttons = () => [...document.querySelectorAll('button')].map(wordsOf);
const FAULT = '/production/sources/s1/errors/71';

test('an error names the release and the task that it came with', async () => {
  await open(at({ errors: [anError({ tasks: [report], likely: true })] }));
  expect(on('Waiting')).toContain('TypeError: total is undefined');
  expect(on('Waiting')).toContain('12×');
  expect(on('Waiting')).toContain('Since v0.8.0, probably caused by “Weekly report”');
  await press('Details of TypeError: total is undefined');
  // What is open says each thing once.
  expect(on('Waiting')).toMatch(/^TypeError: total is undefined ?Fix ?12 times for 5 people, first 3h ago, last 4m ago ?report\.js:12 ?Since v0\.8\.0, probably caused by Weekly report ?Open ?Revert ?Ignore$/);
  expect(control('Weekly report').getAttribute('href')).toBe('/board?task=t1');
  expect(control('Open error').getAttribute('href')).toBe('https://acme.sentry.example/71');
});

test('says what becomes of the repair', async () => {
  const repair = (stage: NonNullable<ErrorNote['repair']>['stage'], tag = '') => ({ repair: { task: { id: 't2', title: 'Total can be missing' }, stage, tag, at: tag ? minutesAgo(180) : null } });
  await open(at({
    errors: [
      anError({ ...repair('back', 'v0.8.1'), fault: { id: '1', title: 'one' } }), anError({ ...repair('in_work'), fault: { id: '2', title: 'two' } }), anError({ ...repair('landed'), fault: { id: '3', title: 'three' } }),
      anError({ ...repair('released', 'v0.8.1'), fault: { id: '4', title: 'four' } }), anError({ ...repair('gone', 'v0.8.1'), fault: { id: '5', title: 'five' } }),
    ],
  }));
  // Only the one that came back needs the person.
  expect(on('Waiting')).toContain('one');
  await production();
  expect(on('Errors')).toContain('1 new error above');
  const facts = [...document.querySelectorAll('.ship-row__fact')].map(wordsOf);
  expect(facts.map((fact) => fact.replace('12× · ', ''))).toEqual([
    'Back after the fix in v0.8.1', 'Being fixed in “Total can be missing”', 'Fixed, not released yet', 'Fixed in v0.8.1, released 3h ago', 'Not seen since v0.8.1',
  ]);
  expect([...document.querySelectorAll('button')].filter((b) => wordsOf(b) === 'Fix')).toHaveLength(1);
});

test('names more than one task without a choice of one', async () => {
  const both = [report, { id: 't2', title: 'Smaller menus' }];
  await open(at({ errors: [anError({ tasks: both })] }));
  expect(on('Waiting')).toContain('Since v0.8.0, with 2 tasks');
  await press('Details of TypeError: total is undefined');
  expect(on('Waiting')).toContain('Since v0.8.0, with Weekly report, Smaller menus');
  // Nobody knows which of them would have to go.
  expect(buttons()).not.toContain('Revert');
  expect(buttons()).toContain('Ignore');
});

test('says once from which work an error is, when each landing is a release', async () => {
  await open(at({ errors: [anError({ since: { repository: '', tag: '', landing: 'Weekly report' }, tasks: [report], likely: true })] }));
  expect(on('Waiting')).toContain('Since “Weekly report”');
  expect(on('Waiting')).not.toContain('probably caused by');
  await pressLine('TypeError: total is undefined');
  expect(on('Waiting')).toMatch(/Since Weekly report ?Open/);
});

test('an error that somebody works on cannot be put aside', async () => {
  await open(at({ errors: [anError({ repair: { task: { id: 't2', title: 'Total' }, stage: 'in_work', tag: '', at: null } })] }));
  await production();
  await press('Details of TypeError: total is undefined');
  expect(on('Errors')).toContain('Being fixed in Total');
  expect(buttons()).not.toContain('Ignore');
});

test('an older error can become a task as well', async () => {
  await open(at({ older: [anError()] }), { [`GET ${FAULT}`]: { ...anError(), prompt: 'Repair it.' } });
  await production();
  await press('1 older');
  expect(control('Fix').title).toBe('Opens a new task for it');
  await press('Fix');
  expect(textIn(field('Prompt'))).toBe('Repair it.');
});

test('a task that repairs an error is read before an agent gets it', async () => {
  const server = await open(at({ errors: [anError()] }), {
    [`GET ${FAULT}`]: { ...anError(), prompt: 'The users of this project have an error.' }, 'POST /tasks': { id: 't9' },
  });
  await press('Fix');
  expect(textIn(field('Prompt'))).toBe('The users of this project have an error.');
  expect(document.body.textContent).not.toContain('Split into'); // it is one error
  server.says.state = at({ errors: [anError({ repair: { task: { id: 't9', title: 'Total' }, stage: 'in_work', tag: '', at: null } })] });
  await press('Add');
  expect(server.sent('POST /tasks')).toEqual([{
    prompt: 'The users of this project have an error.',
    about: { kind: 'error', source: 's1', id: '71', title: 'TypeError: total is undefined', url: 'https://acme.sentry.example/71' },
  }]);
  await production();
  expect(on('Errors')).toContain('Being fixed in “Total”');
});

test('a task that repairs an error is a sheet on a phone, with its text at the foot', async () => {
  windowIs(390);
  const server = await open(at({ errors: [anError()] }), { [`GET ${FAULT}`]: { ...anError(), prompt: 'Repair it.' }, 'POST /tasks': new Refusal(400, 'The model is not known.') });
  await press('Fix');
  expect(document.querySelector('[role="dialog"]')!.classList.contains('is-sheet')).toBe(true);
  expect(textIn(fieldAtFoot()!)).toBe('Repair it.');
  await press('Add task');
  expect(server.sent('POST /tasks')).toMatchObject([{ prompt: 'Repair it.' }]);
  expect(wordsOf(atFoot()[0])).toContain('The task was not added. The model is not known.');
});

test('a task that repairs an error starts as the last task did', async () => {
  localStorage.setItem('wallfacer-new-task-start', 'now');
  const server = await open(at({ errors: [anError()] }), { [`GET ${FAULT}`]: { ...anError(), prompt: 'Repair it.' }, 'POST /tasks': { id: 't9' } });
  await press('Fix');
  await press('Start');
  expect(server.sent('POST /tasks')).toMatchObject([{ start: true }]);
});

test('what was changed in the task is not lost without a question', async () => {
  await open(at({ errors: [anError()] }), { [`GET ${FAULT}`]: { ...anError(), prompt: 'Repair it.' } });
  await press('Fix');
  await fill(field('Prompt'), 'Repair it, and say why.');
  await press('Close');
  expect(document.body.textContent).toContain('Discard task?');
  await press('Keep editing');
  expect(textIn(field('Prompt'))).toBe('Repair it, and say why.');
});

test('an error can be put aside, and is among the older ones', async () => {
  const server = await open(at({ errors: [anError()] }), { [`POST ${FAULT}/aside`]: null });
  await press('Details of TypeError: total is undefined');
  server.says.state = at({ older: [anError({ aside: true })] });
  await press('Ignore');
  expect(server.sent(`POST ${FAULT}/aside`)).toHaveLength(1);
  expect(document.body.textContent).not.toContain('TypeError');
  await production();
  await press('1 older');
  expect(on('Errors')).toContain('TypeError: total is undefined');
  expect(on('Errors')).toContain('Ignored');
});

test('an address that is down comes before everything else', async () => {
  await open(at({
    sources: [{ source: address, known_at: minutesAgo(1), said: '' }],
    errors: [anError({ source: 'a1', tasks: [report], fault: { id: 'down-1', title: 'Returned 502 Bad Gateway', first: minutesAgo(10), url: 'https://tally.example/' } })],
  }));
  expect(on('Waiting')).toMatch(/^tally\.example is down ?Since .+, Returned 502 Bad Gateway/);
  await pressLine('tally.example is down');
  expect(on('Waiting')).toContain('possibly since v0.8.0');
  expect(control('Revert')).toBeTruthy();
  expect(control('Fix')).toBeTruthy();
});

test('says that all is well, and which source does not answer', async () => {
  await open(at({ sources: [{ source: address, known_at: minutesAgo(1), said: '' }, { source: sentry, known_at: minutesAgo(120), problem: 'refused', said: '' }] }));
  await production();
  expect(on('Errors')).toContain('tally.example is up.');
  expect(on('Errors')).toContain('Sentry, acme: The auth token is no longer valid. Showing data from 2h ago.');
});

test('does not say that an address answers when nobody knows', async () => {
  await open(at({ sources: [{ source: address, known_at: minutesAgo(9), problem: 'no_answer', said: '' }] }));
  await production();
  expect(on('Errors')).toContain('tally.example:');
  expect(on('Errors')).not.toContain('tally.example is up.');
});

test('the errors of one workspace are not shown in another', async () => {
  let answer: () => State | Promise<State> = () => at({ errors: [anError()] });
  await openShipping(aPage(), { 'GET /production': () => answer() });
  useWaitingErrors().count = 1;
  await settle();
  expect(on('Waiting')).toContain('TypeError: total is undefined');
  answer = () => new Promise(() => {}); // the other one has no answer yet
  openWorkspace('two');
  expect(useWaitingErrors().count).toBe(0);
  await settle();
  expect(document.body.textContent).not.toContain('TypeError: total is undefined');
});

test('a source is connected in the settings', async () => {
  let answer: Said<'POST /production/sources'> = new Refusal(502, 'The key was refused.');
  const server = await open({ sources: [], errors: [], older: [] }, { 'POST /production/sources': () => answer });
  await settings();
  await press('Set up…');
  await press('Sentry');
  await fill(field('Organization'), ' acme ');
  await fill(field('Token'), 'secret');
  await press('Connect');
  expect(alerts()).toEqual(['Nothing was connected. The key was refused.']);
  answer = sentry;
  server.says.state = at();
  await press('Connect');
  expect(server.sent('POST /production/sources').at(-1)).toEqual({ kind: 'sentry', organization: 'acme', project: '', environment: '', key: 'secret' });
  expect(on('Connected sources')).toContain('Sentry, acme');
  expect(document.querySelector('input[type=password]')).toBeNull();
});

test('a command that fails says what it printed', async () => {
  await open({ sources: [], errors: [], older: [] }, { 'POST /production/sources': new Refusal(502, 'The command failed.', 'production_command_failed', { said: 'no such host' }) });
  await settings();
  await press('Set up…');
  await press('Command');
  await fill(field('Command'), './errors.sh');
  await press('Connect');
  expect(alerts()[0]).toContain('no such host');
});

test('a source is removed after a question', async () => {
  const server = await open(at({ sources: [{ source: command, known_at: null, problem: 'failed', said: 'no such host' }] }), { 'DELETE /production/sources/c1': null });
  await production();
  await press('Sources…');
  expect(on('Connected sources')).toContain('The command failed.');
  expect(on('Connected sources')).toContain('no such host');
  await press('Remove ./errors.sh');
  server.says.state = { sources: [], errors: [], older: [] };
  await press('Remove');
  expect(server.sent('DELETE /production/sources/c1')).toHaveLength(1);
  expect(() => control('Errors')).toThrow(); // it is connected in the settings again
});

test('a new error is on the page without a press', async () => {
  const server = await open(at());
  server.says.state = at({ errors: [anError()] });
  useWaitingErrors().count = 1;
  await settle();
  expect(on('Waiting')).toContain('TypeError: total is undefined');
});
