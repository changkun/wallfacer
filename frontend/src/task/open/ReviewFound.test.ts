// What other agents have found in the work: a line among the checks of an open task, which opens
// to the problems and to who has voted how.
import { beforeEach, expect, test } from 'vitest';
import { defineComponent, h } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookOutcome, HookRun, ReviewVote, StepRun, WorkVerdict } from '../../api/types.gen';
import { alerts, control, FakeStream, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, type Answers } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import { settingsWith } from '../../../tests/models';
import { useConfigStore } from '../../stores/config';
import { useTaskStore } from '../../stores/tasks';
import TaskChecks from './TaskChecks.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/srv/app']);
  useConfigStore().server = settingsWith();
});

const at = (time: string) => `2026-12-29T${time}:00Z`;
const review = (over: Partial<HookRun> = {}): HookRun => ({
  id: 'r1', name: 'Review', kind: 'review', moment: 'landing', of: 'review', method: 'consensus', folder: '', trees: {}, started: at('10:00'), ended: at('10:01'), outcome: 'failed', ...over,
});
const answers = (...outcomes: HookOutcome[]) => outcomes.map((outcome, i) => ({ turn: 2 + i, model: ['opus', 'gpt-5', 'sonnet'][i], outcome }));
const step = (started: string, over: Partial<StepRun> = {}): StepRun => ({ agent: 'impl', turn: 1, started, outcome: 'done', ...over });

const AGAIN = 'POST /tasks/t1/hooks/r1/again';
async function open<Call extends string = never>(run: HookRun, votes: ReviewVote[] | Refusal = [], over: Partial<TaskRecord> = {}, more?: Answers<Call>) {
  const store = useTaskStore();
  store.put(aTask({ id: 't1', status: 'waiting', hooks: [run], ...over }));
  const verdict: WorkVerdict | Refusal = votes instanceof Refusal ? votes : { outcome: run.outcome ?? 'failed', votes };
  const server = serve({ 'GET /tasks/{id}/evidence': { requirements: [] }, 'GET /tasks/{id}/hooks/{run}/verdict': verdict }, more);
  await show(defineComponent(() => () => h(TaskChecks, { task: store.find('t1')! })), { pinia });
  return { server, store };
}
const line = () => textsIn(document.querySelector('.check')!);
/** The lines that are open, each a problem. */
const problems = () => [...document.querySelectorAll('[aria-label="Open"] .check')].map(textsIn);
const reviewers = () => textsIn(document.querySelector('[aria-label="Reviewers"]')!);

test('the line says how the review has ended, with a number where there is one', async () => {
  const { store } = await open(review({ outcome: undefined, ended: undefined, answers: [{ turn: 2 }] }), [], { status: 'in_progress' });
  const becomes = async (run: Partial<HookRun>, over: Partial<TaskRecord> = {}) => { store.put(aTask({ id: 't1', status: 'waiting', hooks: [review(run)], ...over })); await settle(); return line(); };
  expect(line()).toBe('Review Running');
  expect(document.querySelector('summary')).toBeNull(); // nothing to open yet
  expect(await becomes({ outcome: 'passed', answers: answers('passed', 'passed', 'passed') })).toBe('Review Passed');
  expect(await becomes({ outcome: 'passed', answers: answers('passed', 'failed', 'passed') })).toBe('Review 2 of 3 passed');
  expect(await becomes({ outcome: 'failed', problems: 1, answers: answers('failed') })).toBe('Review 1 problem');
  expect(await becomes({ outcome: 'failed' })).toBe('Review Failed');
  expect(await becomes({ outcome: 'impossible' })).toBe('Review Error');
  expect(await becomes({ outcome: 'passed', since: 3 })).toBe('Review 3 commits since Passed');
  expect(await becomes({ outcome: 'passed' }, { steps: [step(at('09:50')), step(at('10:05'))] })).toBe('Review Outdated');
  expect(await becomes({ outcome: 'passed' }, { steps: [step(at('09:50')), step(at('10:05'), { agent: 'hook-look' })] })).toBe('Review Passed');
});

test('its problems are lines with their place, and what several reviewers have found is one of them', async () => {
  const comma = { file: 'internal/csv.go', line: 22, says: 'A name with `=` runs as a formula.' };
  await open(review({ problems: 3, answers: answers('failed', 'failed', 'passed') }), [
    { model: 'opus', outcome: 'failed', requirements: [{ says: 'It works offline', met: false, why: 'It loads a font.' }, { says: 'It is fast', met: true }], faults: [comma] },
    { model: 'gpt-5', outcome: 'failed', requirements: [{ says: 'It works offline', met: false }], faults: [comma, { says: 'Nothing tests the empty list.' }] },
    { model: 'sonnet', outcome: 'passed' },
  ]);
  expect(problems()).toEqual(['It works offline It loads a font. Not met Opus GPT-5', 'csv.go:22 A name with = runs as a formula. Opus GPT-5', 'Nothing tests the empty list. GPT-5']);
  expect(document.querySelector('[title="internal/csv.go:22"]')).not.toBeNull();
  await press(/^It works offline/);
  expect(textsIn(document.querySelector('details[open] > :not(summary)')!)).toMatch(/^It loads a font\. .*Rerun$/);
  expect([...document.querySelectorAll('[aria-label="Reviewers"] [role="img"]')].map((v) => v.getAttribute('aria-label')).filter((l) => /passed|failed/i.test(l!))).toEqual(['Failed', 'Failed', 'Passed']);
});

test('a problem alone is sent to the agent, with where it is and why', async () => {
  const send = 'POST /tasks/t1/feedback';
  const { server } = await open(review({ problems: 2 }), [
    { model: 'opus', outcome: 'failed', requirements: [{ says: 'It works offline', met: false, why: 'It loads a font.' }], faults: [{ file: 'internal/csv.go', line: 22, says: 'A name with `=` runs as a formula.' }] },
  ], {}, { [send]: { status: 'resumed' } });
  await press('Fix', document.querySelectorAll<HTMLElement>('.checks > li')[1]);
  await press('Fix', document.querySelectorAll<HTMLElement>('.checks > li')[0]);
  expect(server.sent(send).map((b) => (b as { message: string }).message.split('\n\n')[1])).toEqual([
    '- `internal/csv.go:22`: A name with `=` runs as a formula.', '- “It works offline” is not met. It loads a font.',
  ]);
});

test('what came of each problem of a debate is a word, and those that were withdrawn come last', async () => {
  await open(review({ method: 'debate', problems: 2, answers: answers('failed') }), [{ model: 'opus', outcome: 'failed', faults: [
    { file: 'a.go', line: 1, says: 'It leaks.', state: 'withdrawn', answer: 'It is closed in line 9.' },
    { file: 'b.go', says: 'It is slow.', state: 'agreed', answer: 'Yes, for long lists.' },
    { file: 'c.go', line: 3, says: 'It is wrong.', state: 'disputed', answer: 'The test covers it.' },
  ] }]);
  expect(problems()).toEqual(['b.go It is slow. Agent: Yes, for long lists. Accepted', 'c.go:3 It is wrong. Agent: The test covers it. Disputed']);
  expect(textsIn(document.querySelector('.folded')!)).toBe('a.go:1 It leaks. Agent: It is closed in line 9. Withdrawn');
  expect(document.querySelector('.check__by')).toBeNull(); // there is only one reviewer
});

test('a reviewer who gave no vote has why', async () => {
  await open(review({ outcome: 'impossible', answers: answers('impossible', 'passed') }), [{ model: 'opus', outcome: 'impossible', says: 'The model did not answer.' }, { model: 'gpt-5', outcome: 'passed' }]);
  await press(/^Review/);
  expect([...document.querySelectorAll('[aria-label="Problems"] .check')].map(textsIn)).toEqual(['The model did not answer. Opus']);
});

test('one that passed has only its reviewers, and it can run again while the task waits', async () => {
  const { server, store } = await open(review({ outcome: 'passed', answers: answers('passed', 'passed') }), [{ model: 'opus', outcome: 'passed' }, { model: 'gpt-5', outcome: 'passed' }], {}, { [AGAIN]: { status: 'running' } });
  await press(/^Review/);
  expect(document.querySelector('[aria-label="Problems"]')).toBeNull();
  expect(reviewers()).toMatch(/Opus.*GPT-5/);
  await press('Rerun');
  expect(server.sent(AGAIN)).toHaveLength(1);
  store.put(aTask({ id: 't1', status: 'committing', hooks: [review({ outcome: 'passed' })] }));
  await settle();
  expect(() => control('Rerun')).toThrow();
});

test('a review of an earlier version has its text, and one that cannot be loaded says so', async () => {
  await open(review({ method: undefined, problems: 2, answers: [{ turn: 3, outcome: 'failed' }] }), new Refusal(404, 'There is no verdict.'));
  await press(/^Review/);
  FakeStream.of('/tasks/t1/hooks/r1/output?answer=0').print('It breaks the export.');
  await expect.poll(() => textsIn(document.querySelector('details[open] > :not(summary)')!)).toBe('It breaks the export. Rerun');
  expect(alerts()).toEqual([]);
});

test('a verdict that could not be loaded is not a review without problems', async () => {
  await open(review({ problems: 2 }), new Refusal(500, 'The file is damaged.'));
  expect(line()).toBe('Review 2 problems');
  await press(/^Review/);
  expect(alerts()[0]).toMatch(/^The review could not be loaded\. The file is damaged\./);
});
