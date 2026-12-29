import { beforeEach, expect, test } from 'vitest';
import { defineComponent, h } from 'vue';
import type { Requirement, TaskEvent, TaskRecord } from '../../api/types';
import type { Evidence, ReviewTranscript } from '../../api/types.gen';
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
const at = '2026-12-29T10:00:00Z';
const event = (id: number, event_type: TaskEvent['event_type'], data: unknown): TaskEvent => ({ id, task_id: 't1', event_type, data, created_at: at });
const tested = (first: number, result: string) => [event(first, 'span_start', { phase: 'agent_turn', label: `test_${first}` }), event(first + 1, 'output', { result })];

const NO_REVIEW: ReviewTranscript = { session_id: '', running: false, forks: [] };
const REVIEW: ReviewTranscript = {
  session_id: 'r1', running: false,
  config: { forks: 1, max_rounds: 2, cost_cap: 1000, critics: ['claude'], author: 'claude' }, outcome: { termination: 'cost-cap', total_attacks: 2, by_status: {}, wall_seconds: 95, tokens: 1000 },
  forks: [{ index: 1, rounds: [
    { round: 1, role: 'critic', ts: at, body: '## c1-1 [internal/report/csv.go:22]\n\nclaim: A name with `=` runs as a formula.\n\nexpected violation: A name must stay a text.\n\nreproduction:\n```\ntally export\n```\n\n## c1-2 [internal/report/csv.go:20]\n\nclaim: The hours count for the first day.' },
    { round: 2, role: 'proposer', ts: at, body: 'agree c1-1: It is written as it is.\nrebut c1-2: `tally week` does the same.' },
  ] }],
};

interface With { requirements?: Requirement[] | (() => Evidence) | Refusal; review?: ReviewTranscript | Refusal; events?: TaskEvent[] }
async function open({ requirements = [], review = NO_REVIEW, events = [] }: With, over: Partial<TaskRecord> = {}) {
  const store = useTaskStore();
  store.put(aTask({ id: 't1', status: 'waiting', ...over }));
  const server = serve({ 'GET /tasks/{id}/evidence': Array.isArray(requirements) ? { requirements } : requirements, 'GET /tasks/{id}/review/transcript': review });
  await show(defineComponent(() => () => h(TaskChecks, { task: store.find('t1')!, events })), { pinia });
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
    'The theme stays after a reload Screenshot', 'export keeps names with commas Test', 'One line for each week Before the last change',
    'It works with a bank account There is no test account. Not checked',
  ]);
  expect(document.querySelectorAll('[aria-label="Failed before the change, passes now"]')).toHaveLength(1);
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

test('a fault that was fixed before the last change is not shown as fixed', async () => {
  await open({ requirements: [{ ...TEST, old: true }] });
  expect(rows()).toEqual(['export keeps names with commas Before the last change']);
  expect(document.querySelector('[aria-label="Failed before the change, passes now"]')).toBeNull();
});

test('what could not be loaded is not called unchecked', async () => {
  await open({ requirements: new Refusal(500, 'The file is damaged.') });
  expect(alerts()).toEqual(['The requirements could not be loaded. The file is damaged.Try again']);
  expect(wordsOf(document.body)).not.toContain('Not checked');
});

test('a test is a line, and a press on it opens its report and those before', async () => {
  await open({ events: [...tested(1, 'It does not build.'), ...tested(3, 'All of it works.')] }, { last_test_result: 'pass', tested: { '/srv/app': { on: 'b1', since: 2 } } });
  expect(rows()).toEqual(['Test 2 commits since Passed']);
  await press(/^Test/);
  expect(shown()[0]).toMatch(/^All of it works\. Earlier test/);
  await press(/^Earlier test/);
  expect(shown()[0]).toContain('It does not build.');
});

test('how a test stands is a word at the end of its line', async () => {
  const { store } = await open({ events: tested(1, 'No.') }, { last_test_result: 'fail', test_fail_count: 3 });
  const becomes = async (over: Partial<TaskRecord>) => { store.put(aTask({ id: 't1', status: 'waiting', ...over })); await settle(); return rows(); };
  expect(rows()).toEqual(['Test 3 times in a row Failed']);
  expect(await becomes({ last_test_result: 'unknown' })).toEqual(['Test Inconclusive']);
  expect(await becomes({ status: 'in_progress', is_test_run: true, last_test_result: 'fail' })).toEqual(['Test Running']);
  expect(await becomes({})).toEqual(['Test Before the last change']);
});

test('a review is a line with its worst problem, and opens a line for each of them', async () => {
  await open({ review: REVIEW }, { review_outcome: 'attacks', review_unresolved: 2, review_headline: 'A name with `=` runs as a formula.' });
  expect(rows()).toEqual(['Review A name with = runs as a formula. 2 problems']);
  await press(/^Review/);
  const problems = document.querySelector('[aria-label="Problems"]')!;
  expect(rows(problems)).toEqual(['csv.go:22 A name with = runs as a formula. Confirmed', 'csv.go:20 The hours count for the first day. Disputed']);
  expect(document.querySelector('details[open]')!.textContent).toContain('1 reviewer · 2 rounds · 1m 35s · Token limit reached');
  await press(/^csv.go:22/);
  expect(textsIn(problems.querySelector('details[open] > :not(summary)')!)).toBe('A name must stay a text. tally export Agent It is written as it is.');
});

test('a review that found nothing, one that was cut short, and one before the last change', async () => {
  const { store } = await open({ review: REVIEW }, { review_outcome: 'clean' });
  const becomes = async (over: Partial<TaskRecord>) => { store.put(aTask({ id: 't1', status: 'waiting', ...over })); await settle(); return rows(); };
  expect(rows()).toEqual(['Review Passed']);
  expect(await becomes({ review_outcome: 'unfinished', review_reason: 'The model did not answer.' })).toEqual(['Review The model did not answer. Incomplete']);
  expect(await becomes({})).toEqual(['Review Before the last change']);
});

test('what was not checked asks for the eye once the work waits', async () => {
  const { store } = await open({ requirements: [NONE, OUTPUT] }, { status: 'in_progress' });
  const before = marks();
  store.put(aTask({ id: 't1', status: 'waiting' }));
  await settle();
  expect([before, marks()]).toEqual([['todo', 'todo'], ['wait', 'wait']]);
});
