import { beforeEach, expect, test } from 'vitest';
import type { Requirement, TaskRecord } from '../../api/types';
import type { Evidence } from '../../api/types.gen';
import { alerts, press, Refusal, serve, show, stores, textsIn, wordsOf } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import { useTaskStore } from '../../stores/tasks';
import { defineComponent, h } from 'vue';
import TaskRequirements from './TaskRequirements.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const PICTURE: Requirement = { given: 1, says: 'The theme stays after a reload', by: 'picture', file: 'a1b2.png' };
const TEST: Requirement = { says: '`export` keeps names with commas', by: 'test', run: 'go test ./csv', before: '--- FAIL: TestCommas', after: 'ok csv' };
const OUTPUT: Requirement = { says: 'One line for each week', by: 'output', run: 'tally month', after: 'week,hours', old: true };
const NONE: Requirement = { given: 2, says: 'It works with a bank account', by: 'none', why: 'There is no test account.' };

async function open(requirements: Requirement[] | (() => Evidence) | Refusal, over: Partial<TaskRecord> = {}) {
  const store = useTaskStore();
  store.put(aTask({ id: 't1', status: 'waiting', ...over }));
  const server = serve({ 'GET /tasks/{id}/evidence': Array.isArray(requirements) ? { requirements } : requirements });
  await show(defineComponent(() => () => h(TaskRequirements, { task: store.find('t1')! })), { pinia });
  return { server, store };
}
const rows = () => [...document.querySelectorAll('.requirement')].map(textsIn);
const head = () => textsIn(document.querySelector('header')!);
const shown = () => [...document.querySelectorAll('details[open] > :not(summary)')].map(textsIn);

test('a line for each requirement ends with what there is for it', async () => {
  await open([PICTURE, TEST, OUTPUT, NONE]);
  expect(rows()).toEqual([
    'The theme stays after a reload Screenshot', 'export keeps names with commas Test', 'One line for each week Before the last change',
    'It works with a bank account There is no test account. Not checked',
  ]);
  expect(head()).toBe('Requirements 1 not checked');
  expect(document.querySelectorAll('[aria-label="Failed before the change, passes now"]')).toHaveLength(1);
  expect(wordsOf(document.body)).not.toMatch(/passed/i);
});

test('a press on a line opens what was shown', async () => {
  await open([PICTURE, TEST, NONE]);
  expect(shown()).toEqual([]);
  await press(/^export keeps names/);
  expect(shown()).toEqual(['go test ./csv Before the change --- FAIL: TestCommas Now ok csv']);
  await press(/^The theme stays/);
  const picture = document.querySelector<HTMLImageElement>('details[open] a > img')!;
  expect(picture.alt).toBe(PICTURE.says);
  expect(picture.closest('a')!.getAttribute('href')).toContain('/tasks/t1/evidence/a1b2.png');
  expect(document.querySelectorAll('summary')).toHaveLength(2);
});

test('what was not checked is said before and after the work, and only a finished one asks for the eye', async () => {
  const none = [{ ...NONE, why: undefined }];
  const { server, store } = await open(none, { status: 'in_progress' });
  expect([head(), ...rows()]).toEqual(['Requirements', 'It works with a bank account Not checked']);
  store.put(aTask({ id: 't1', status: 'waiting', updated_at: '2026-12-29T10:00:00Z' }));
  await expect.poll(() => server.sent('GET /tasks/t1/evidence').length).toBe(2);
  await expect.poll(head).toBe('Requirements 1 not checked');
});

test('without a requirement nothing is set, and afterwards nothing was checked', async () => {
  const { store } = await open([], { status: 'backlog' });
  expect(textsIn(document.body)).toBe('Requirements Not set');
  store.put(aTask({ id: 't1', status: 'waiting' }));
  await expect.poll(() => textsIn(document.body)).toBe('Requirements Not checked');
});

test('a fault that was fixed before the last change is not shown as fixed', async () => {
  await open([{ ...TEST, old: true }]);
  expect(rows()).toEqual(['export keeps names with commas Before the last change']);
  expect(document.querySelector('[aria-label="Failed before the change, passes now"]')).toBeNull();
});

test('what could not be loaded is not called unchecked', async () => {
  await open(new Refusal(500, 'The file is damaged.'));
  expect(alerts()).toEqual(['The requirements could not be loaded. The file is damaged.Try again']);
  expect(head()).toBe('Requirements');
});
