import { beforeEach, expect, test } from 'vitest';
import { defineComponent, h } from 'vue';
import type { Requirement, TaskRecord } from '../../api/types';
import type { Evidence, HookRun, LandingStop } from '../../api/types.gen';
import { alerts, aWorkspace, control, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers } from '../../../tests/page';
import { aTask, toTask } from '../../../tests/task';
import { GLYPH_COLOR } from '../../lib/labels';
import { useTaskStore } from '../../stores/tasks';
import { useToastStore } from '../../ui/toast';
import TaskChecks from './TaskChecks.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const PICTURE: Requirement = { given: 1, says: 'The theme stays after a reload', by: 'picture', file: 'a1b2.png' };
const TEST: Requirement = { says: '`export` keeps names with commas', by: 'test', run: 'go test ./csv', before: '--- FAIL: TestCommas', after: 'ok csv' };
const OUTPUT: Requirement = { says: 'One line for each week', by: 'output', run: 'tally month', after: 'week,hours', old: true };
const NONE: Requirement = { given: 2, says: 'It works with a bank account', by: 'none', why: 'There is no test account.' };
const aRun = (name: string, outcome?: HookRun['outcome']): HookRun => ({
  id: name, name, kind: 'command', moment: 'done', of: name, folder: '/srv/app', trees: {}, started: '2026-12-29T10:00:00Z', ended: outcome && '2026-12-29T10:01:00Z', outcome,
});
interface With { requirements?: Requirement[] | (() => Evidence) | Refusal }
async function open<Call extends string = never>({ requirements = [] }: With, over: Partial<TaskRecord> = {}, answers?: Answers<Call>) {
  const store = useTaskStore();
  store.put(aTask({ id: 't1', status: 'waiting', ...over }));
  const server = serve({ 'GET /tasks/{id}/evidence': Array.isArray(requirements) ? { requirements } : requirements }, answers);
  await show(defineComponent(() => () => h(TaskChecks, { task: store.find('t1')! })), { pinia });
  await settle();
  return { server, store };
}
/** The lines that are to be seen. */
const rows = (within: ParentNode = document) => [...within.querySelectorAll('.check')].filter((r) => !r.closest('details:not([open]) > :not(summary)')).map(textsIn);
/** What is said of all that is not open. */
const rest = () => textsIn(document.querySelector('.folded') ?? document.createElement('p'));
/** The states that the marks have a color for. */
const marks = () => [...document.querySelectorAll('.check__mark > svg')].map((m) => Object.entries(GLYPH_COLOR).find(([, color]) => m.getAttribute('style')?.includes(color))?.[0]);
const shown = () => [...document.querySelectorAll('details[open] > :not(summary)')].map(textsIn);

test('what has no proof is a line, and what the agent has shown is one that opens and is never called passed', async () => {
  await open({ requirements: [PICTURE, TEST, OUTPUT, NONE] });
  expect(rows()).toEqual(['One line for each week Outdated', 'It works with a bank account There is no test account. Not checked', '2 requirements checked']);
  // Its parts are read out as words of their own.
  expect(wordsOf(document.querySelectorAll('.check__says')[1])).toBe('It works with a bank account There is no test account. Not checked');
  await press('2 requirements checked');
  expect(rows().slice(-2)).toEqual(['The theme stays after a reload Screenshot', 'export keeps names with commas Test']);
  expect(wordsOf(document.body)).not.toMatch(/passed/i);
});

test('a press on a line opens what was shown', async () => {
  await open({ requirements: [PICTURE, TEST, NONE] });
  expect(shown()).toEqual([]);
  await press('2 requirements checked');
  await press(/^export keeps names/);
  expect(shown().at(-1)).toBe('go test ./csv Before --- FAIL: TestCommas After ok csv');
  await press(/^The theme stays/);
  const picture = document.querySelector<HTMLImageElement>('details[open] a > img')!;
  expect(picture.alt).toBe(PICTURE.says);
  expect(picture.closest('a')!.getAttribute('href')).toContain('/tasks/t1/evidence/a1b2.png');
});

test('on a phone a line begins at the edge, and an arrow after its words tells that it opens', async () => {
  windowIs(390);
  await open({ requirements: [OUTPUT, NONE] });
  const icons = (name: RegExp) => {
    const says = line(name).querySelector('.check__says')!;
    return [...line(name).querySelectorAll('.check svg')].map((icon) => (says.compareDocumentPosition(icon) & Node.DOCUMENT_POSITION_PRECEDING ? 'mark' : 'arrow'));
  };
  expect([icons(/^One line for each week/), icons(/^It works with a bank/)]).toEqual([['mark', 'arrow'], ['mark']]);
  // The arrow follows the last word at once, so no line ends between them.
  expect(line(/^One line for each week/).querySelector('.check__says')!.textContent).toMatch(/Outdated$/);
  await press(/^One line for each week/);
  expect(shown()).toEqual(['tally month week,hours']);
});

test('in the backlog there are only the requirements, without how they stand', async () => {
  await open({ requirements: [NONE] }, { status: 'backlog' });
  expect(textsIn(document.body)).toBe('Requirements It works with a bank account There is no test account.');
});

test('changes for which the agent has shown nothing are not checked, and work without changes needs no check', async () => {
  const { store } = await open({}, { status: 'in_progress', evidence: { nothing: true } });
  const becomes = async (over: Partial<TaskRecord>) => { store.put(aTask({ id: 't1', ...over })); await settle(); return textsIn(document.body); };
  expect(textsIn(document.body)).toBe(''); // it still works on them
  expect(await becomes({ status: 'waiting', evidence: { nothing: true } })).toBe('Open Changes Not checked Fix');
  expect(marks()).toEqual(['wait']);
  expect(await becomes({ status: 'waiting' })).toBe('');
});

test('the lines have their room before they are there', async () => {
  let answer = (_: Evidence) => {};
  await open({ requirements: (() => new Promise<Evidence>((done) => { answer = done; })) as unknown as () => Evidence }, { evidence: { shown: 1, not_checked: 1 } });
  expect(textsIn(document.querySelector('h3')!)).toBe('Open');
  expect([...document.querySelectorAll('.loading-lines')].map((l) => l.children.length)).toEqual([1, 1]); // the open one, and the line for the rest
  answer({ requirements: [PICTURE, NONE] });
  await expect.poll(rows).toHaveLength(2);
  expect(document.querySelector('.loading-lines')).toBeNull();
});

test('a line that is there does not move when the others are loaded', async () => {
  let answer = (_: Evidence) => {};
  const hooks = [aRun('make test', 'failed')];
  await open({ requirements: (() => new Promise<Evidence>((done) => { answer = done; })) as unknown as () => Evidence }, { hooks, evidence: { shown: 0, not_checked: 1 } });
  expect([rows(), document.querySelectorAll('.loading-lines > i').length]).toEqual([[], 2]);
  answer({ requirements: [NONE] });
  await expect.poll(rows).toEqual(['make test Failed', 'It works with a bank account There is no test account. Not checked']);
});

test('what has run is there when the others could not be loaded', async () => {
  await open({ requirements: new Refusal(500, 'The file is damaged.') }, { hooks: [aRun('make test', 'failed')], evidence: { shown: 0, not_checked: 1 } });
  expect(alerts()).toHaveLength(1);
  expect(rows()).toEqual(['make test Failed']);
});

test('what needs the person comes first, and what has passed is one line that opens', async () => {
  const hooks = [aRun('make lint', 'passed'), aRun('make slow'), aRun('mypy', 'impossible'), aRun('make docs', 'passed'), aRun('make test', 'failed')];
  const { store } = await open({ requirements: [PICTURE, NONE] }, { hooks });
  expect(rows()).toEqual([
    'make test Failed', 'It works with a bank account There is no test account. Not checked', 'mypy Error', 'make slow Running', '2 checks passed, 1 requirement checked',
  ]);
  await press(/^2 checks passed/);
  expect(rows().slice(-3)).toEqual(['make lint Passed', 'make docs Passed', 'The theme stays after a reload Screenshot']);
  // It stays open when there is one more.
  store.put(aTask({ id: 't1', status: 'waiting', hooks: hooks.map((h) => (h.name === 'make slow' ? aRun('make slow', 'passed') : h)) }));
  await settle();
  expect(rows().slice(-5, -1)).toEqual(['3 checks passed, 1 requirement checked', 'make lint Passed', 'make slow Passed', 'make docs Passed']);
});

test('one that has passed alone has its name', async () => {
  await open({}, { hooks: [aRun('make test', 'passed')] });
  expect(rows()).toEqual(['make test Passed']);
  expect(document.querySelector('h3')).toBeNull(); // nothing is open
});

const FEEDBACK = 'POST /tasks/t1/feedback';
const line = (name: RegExp) => [...document.querySelectorAll<HTMLElement>('.checks > li')].find((l) => name.test(textsIn(l)))!;
const fix = (what: string) => ({ message: `Put this right, and check that it holds:\n\n${what}` });

test('each line that is open has a button that sends the agent exactly that', async () => {
  const { server } = await open({ requirements: [NONE, OUTPUT, PICTURE] }, { hooks: [aRun('make test', 'failed')] }, { [FEEDBACK]: { status: 'resumed' } });
  await press('Fix', line(/^make test/));
  await press('Fix', line(/^It works with a bank/));
  await press('Fix all');
  expect(server.sent(FEEDBACK)).toEqual([
    fix('- `make test` fails.'), fix('- “It works with a bank account” was not checked.'),
    fix('- `make test` fails.\n- “It works with a bank account” was not checked.\n- “One line for each week” was not checked since the last change.'),
  ]);
});

test('a message that was not sent says so', async () => {
  await open({}, { hooks: [aRun('make test', 'failed')] }, { [FEEDBACK]: new Refusal(409, 'The task is being merged.') });
  expect(() => control('Fix all')).toThrow(); // it is the only one
  await press('Fix');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The message was not sent. The task is being merged.']);
});

test('nothing is sent while the agent works, and one that could not run is run again', async () => {
  const again = 'POST /tasks/t1/hooks/mypy/again';
  const { server, store } = await open({}, { hooks: [aRun('make test', 'failed'), aRun('mypy', 'impossible')] }, { [again]: { status: 'running' } });
  await press('Rerun', line(/^mypy/));
  expect(server.sent(again)).toHaveLength(1);
  store.put(aTask({ id: 't1', status: 'in_progress', hooks: [aRun('make test', 'failed')] }));
  await settle();
  expect(rows()).toEqual(['make test Failed']);
  expect(() => control('Fix')).toThrow();
});

const STOP = { problem: 'refused' as const, text: 'The remote of tally does not take the push to main.', detail: 'remote: main is protected' };
const stopped = (stop: LandingStop): Partial<TaskRecord> => ({ session_id: 's', landing: { accepted_at: '', stop } });

test('a merge that was stopped stands before what was checked, with the words of git, and is tried again', async () => {
  const { server } = await open({ requirements: [NONE] }, stopped(STOP), { 'POST /tasks/t1/done': { status: 'ok' } });
  expect(rows()).toEqual([STOP.text, 'It works with a bank account There is no test account. Not checked']);
  await press('Output');
  expect(textsIn(document.querySelector('details[open]')!)).toBe(`Output ${STOP.detail}`);
  expect(control('Retry merge').classList.contains('merges'), 'is green, as what merges is everywhere').toBe(true);
  await press('Retry merge');
  expect(server.sent('POST /tasks/t1/done')).toEqual([{}]);
});

test('a check that stops the merge is one line, with all of its output, and goes to the agent or is tried again', async () => {
  const failed: HookRun = { ...aRun('make check', 'failed'), moment: 'landing' };
  const stop = { problem: 'check' as const, text: '`make check` fails with the work on main of tally. The agent tried 3 times.', detail: 'the end' };
  const { server, store } = await open({}, { ...stopped(stop), hooks: [failed] }, {
    'GET /tasks/{id}/hooks/{run}/output': new Response('the beginning\nthe end'), 'POST /tasks/t1/done': { status: 'ok' }, [FEEDBACK]: { status: 'ok' },
  });
  expect(rows()).toEqual(['make check fails with the work on main of tally. The agent tried 3 times.']);
  await press('Output');
  expect(textsIn(document.querySelector('details[open]')!)).toContain('the beginning');
  await press('Fix');
  expect(server.sent(FEEDBACK)).toEqual([{ message: `Put this right, and check that it holds:\n\n- ${stop.text}` }]);
  await press('Retry merge');
  expect(server.sent('POST /tasks/t1/done')).toEqual([{}]);

  // The agent can do nothing about a command that could not run.
  store.put(aTask({ id: 't1', status: 'waiting', ...stopped({ ...stop, text: 'The check `make check` could not run.' }), hooks: [{ ...failed, outcome: 'impossible' }] }));
  await settle();
  expect(rows()).toEqual(['The check make check could not run.']);
  expect(() => control('Fix')).toThrow();
  // Each problem of a review stays a line of its own.
  store.put(aTask({ id: 't1', status: 'waiting', ...stopped({ ...stop, text: 'The work does not pass the review.' }), hooks: [{ ...failed, name: 'Review', kind: 'review' }] }));
  await settle();
  expect(rows()).toHaveLength(2);
});

test('what was stopped is no merge where the workspace opens pull requests, and waits for the hooks that are allowed first', async () => {
  const { workspace } = aWorkspace('one', ['/srv/app']);
  openWorkspace('one', ['/srv/app'], { workspace: { ...workspace, shipping: { ...workspace.shipping, land: 'pull' } } });
  const { store } = await open({}, stopped({ problem: 'host', text: 'GitHub is not connected.' }));
  expect(control('Retry').title).toBe('Create pull request');
  store.put(aTask({ id: 't1', status: 'waiting', ...stopped({ problem: 'hooks', text: 'tally has hooks.' }), held_hooks: { moment: 'landing', folder: '/srv/app' } }));
  await settle();
  expect(rows()).toEqual(['tally has hooks.']);
  expect(() => control('Retry')).toThrow();
});

test('an agent that has had its turns goes on from its line', async () => {
  openWorkspace();
  const question = toTask('m1', 'Is it Find now?', { from: { kind: 'task', task: 't2' }, asks: true });
  const { server, store } = await open({}, { session_id: 's', alone: 5, inbox: [question] }, { 'POST /tasks/t1/resume': { status: 'resumed' } });
  expect(rows()).toEqual(['Paused after 5 turns']);
  await press('Resume');
  expect(server.sent('POST /tasks/t1/resume')).toHaveLength(1);
  store.put(aTask({ id: 't1', status: 'waiting', session_id: 's', alone: 4, inbox: [question] }));
  await settle();
  expect(rows()).toEqual([]);
});

test('what could not be loaded is not called unchecked', async () => {
  await open({ requirements: new Refusal(500, 'The file is damaged.') });
  expect(alerts()).toEqual(['The requirements could not be loaded. The file is damaged.Retry']);
  expect(wordsOf(document.body)).not.toContain('Not checked');
});

test('what was not checked asks for the eye once the work waits', async () => {
  const { store } = await open({ requirements: [NONE, OUTPUT] }, { status: 'in_progress' });
  const before = marks();
  expect(rest()).toBe('1 not checked, 1 outdated');
  store.put(aTask({ id: 't1', status: 'waiting' }));
  await settle();
  expect([before, marks()]).toEqual([[], ['wait', 'wait']]);
});
