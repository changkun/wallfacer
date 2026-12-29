import { beforeEach, expect, test } from 'vitest';
import { defineComponent, h } from 'vue';
import type { Requirement, TaskRecord } from '../../api/types';
import type { Evidence, HookRun } from '../../api/types.gen';
import { alerts, press, Refusal, serve, settle, show, stores, textsIn, wordsOf } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import { GLYPH_COLOR } from '../../lib/labels';
import { useTaskStore } from '../../stores/tasks';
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
async function open({ requirements = [] }: With, over: Partial<TaskRecord> = {}) {
  const store = useTaskStore();
  store.put(aTask({ id: 't1', status: 'waiting', ...over }));
  const server = serve({ 'GET /tasks/{id}/evidence': Array.isArray(requirements) ? { requirements } : requirements });
  await show(defineComponent(() => () => h(TaskChecks, { task: store.find('t1')! })), { pinia });
  await settle();
  return { server, store };
}
/** The lines that are to be seen. */
const rows = (within: ParentNode = document) => [...within.querySelectorAll('.check')].filter((r) => !r.closest('details:not([open]) > :not(summary)')).map(textsIn);
/** The states that the marks have a color for. */
const marks = () => [...document.querySelectorAll('.check__mark > svg')].map((m) => Object.entries(GLYPH_COLOR).find(([, color]) => m.getAttribute('style')?.includes(color))?.[0]);
const shown = () => [...document.querySelectorAll('details[open] > :not(summary)')].map(textsIn);

test('a line for each requirement ends with what the agent shows for it, which is never called passed', async () => {
  await open({ requirements: [PICTURE, TEST, OUTPUT, NONE] });
  expect(rows()).toEqual([
    'One line for each week Outdated', 'It works with a bank account There is no test account. Not checked',
    'The theme stays after a reload Screenshot', 'export keeps names with commas Test',
  ]);
  expect(wordsOf(document.body)).not.toMatch(/passed/i);
});

test('a press on a line opens what was shown', async () => {
  await open({ requirements: [PICTURE, TEST, NONE] });
  expect(shown()).toEqual([]);
  await press(/^export keeps names/);
  expect(shown()).toEqual(['go test ./csv Before the change --- FAIL: TestCommas Now ok csv']);
  await press(/^The theme stays/);
  const picture = document.querySelector<HTMLImageElement>('details[open] a > img')!;
  expect(picture.alt).toBe(PICTURE.says);
  expect(picture.closest('a')!.getAttribute('href')).toContain('/tasks/t1/evidence/a1b2.png');
  expect(document.querySelectorAll('summary')).toHaveLength(2);
});

test('in the backlog there are only the requirements, without how they stand', async () => {
  await open({ requirements: [NONE] }, { status: 'backlog' });
  expect(textsIn(document.body)).toBe('Requirements It works with a bank account There is no test account.');
});

test('changes for which the agent has shown nothing are not checked, and work without changes needs no check', async () => {
  const { store } = await open({}, { status: 'in_progress', evidence: { nothing: true } });
  const becomes = async (over: Partial<TaskRecord>) => { store.put(aTask({ id: 't1', ...over })); await settle(); return textsIn(document.body); };
  expect(textsIn(document.body)).toBe(''); // it still works on them
  expect(await becomes({ status: 'waiting', evidence: { nothing: true } })).toBe('Checks Changes Not checked');
  expect(marks()).toEqual(['wait']);
  expect(await becomes({ status: 'waiting' })).toBe('');
});

test('the lines have their room before they are there', async () => {
  let answer = (_: Evidence) => {};
  await open({ requirements: (() => new Promise<Evidence>((done) => { answer = done; })) as unknown as () => Evidence }, { evidence: { shown: 1, not_checked: 1 } });
  expect(textsIn(document.querySelector('h3')!)).toBe('Checks');
  expect(document.querySelectorAll('.loading-lines > i')).toHaveLength(2);
  answer({ requirements: [PICTURE, NONE] });
  await expect.poll(rows).toHaveLength(2);
  expect(document.querySelector('.loading-lines')).toBeNull();
});

test('a line that is there does not move when the others are loaded', async () => {
  let answer = (_: Evidence) => {};
  const hooks = [aRun('make slow')];
  await open({ requirements: (() => new Promise<Evidence>((done) => { answer = done; })) as unknown as () => Evidence }, { hooks, evidence: { shown: 0, not_checked: 1 } });
  expect([rows(), document.querySelectorAll('.loading-lines > i').length]).toEqual([[], 2]);
  answer({ requirements: [NONE] });
  await expect.poll(rows).toEqual(['It works with a bank account There is no test account. Not checked', 'make slow Running']);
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
    'make test Failed', 'It works with a bank account There is no test account. Not checked', 'mypy Error', 'make slow Running',
    'The theme stays after a reload Screenshot', '2 passed',
  ]);
  await press('2 passed');
  expect(rows().slice(-3)).toEqual(['2 passed', 'make lint Passed', 'make docs Passed']);
  // It stays open when there is one more.
  store.put(aTask({ id: 't1', status: 'waiting', hooks: hooks.map((h) => (h.name === 'make slow' ? aRun('make slow', 'passed') : h)) }));
  await settle();
  expect(rows().slice(-4)).toEqual(['3 passed', 'make lint Passed', 'make slow Passed', 'make docs Passed']);
});

test('one that has passed alone has its name', async () => {
  await open({}, { hooks: [aRun('make test', 'passed')] });
  expect(rows()).toEqual(['make test Passed']);
});

test('what could not be loaded is not called unchecked', async () => {
  await open({ requirements: new Refusal(500, 'The file is damaged.') });
  expect(alerts()).toEqual(['The requirements could not be loaded. The file is damaged.Try again']);
  expect(wordsOf(document.body)).not.toContain('Not checked');
});

test('what was not checked asks for the eye once the work waits', async () => {
  const { store } = await open({ requirements: [NONE, OUTPUT] }, { status: 'in_progress' });
  const before = marks();
  store.put(aTask({ id: 't1', status: 'waiting' }));
  await settle();
  expect([before, marks()]).toEqual([['todo', 'todo'], ['wait', 'wait']]);
});
