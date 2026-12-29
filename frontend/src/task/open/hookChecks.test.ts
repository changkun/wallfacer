// The commands and agents that have run on the work, among the checks of an open task.
import { beforeEach, expect, test } from 'vitest';
import { defineComponent, h } from 'vue';
import type { TaskRecord } from '../../api/types';
import type { HookRun, StepRun } from '../../api/types.gen';
import { control, FakeStream, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, type Answers } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import { settingsWith } from '../../../tests/models';
import { useConfigStore } from '../../stores/config';
import { useTaskStore } from '../../stores/tasks';
import { useToastStore } from '../../ui/toast';
import TaskChecks from './TaskChecks.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/srv/app']);
  useConfigStore().server = settingsWith();
});

const at = (time: string) => `2026-12-29T${time}:00Z`;
const run = (name: string, over: Partial<HookRun> = {}): HookRun => ({
  id: name.replaceAll(' ', '-'), name, kind: 'command', moment: 'done', of: name, folder: '/srv/app', trees: {}, started: at('10:00'), ended: at('10:01'), outcome: 'passed', ...over,
});
const under = (name: string) => run(name, { ended: undefined, outcome: undefined });
const step = (started: string, over: Partial<StepRun> = {}): StepRun => ({ agent: 'impl', turn: 1, started, ...over });

const AGAIN = 'POST /tasks/t1/hooks/make-test/again';
async function open<Call extends string = never>(hooks: HookRun[], over: Partial<TaskRecord> = {}, answers?: Answers<Call>) {
  const store = useTaskStore();
  store.put(aTask({ id: 't1', status: 'waiting', hooks, ...over }));
  const server = serve({ 'GET /tasks/{id}/evidence': { requirements: [] } }, answers);
  await show(defineComponent(() => () => h(TaskChecks, { task: store.find('t1')! })), { pinia });
  return { server, store };
}
const rows = () => [...document.querySelectorAll('.check')].map(textsIn);
const shown = () => [...document.querySelectorAll('details[open] > :not(summary)')].map(textsIn);
const outputOf = (id: string, answer = '') => FakeStream.of(`/tasks/t1/hooks/${id}/output${answer}`);

test('each run is a line with how it has ended, those that are alike in the order of the task', async () => {
  await open([
    run('make check', { moment: 'landing', outcome: 'stopped' }), run('npm ci', { moment: 'made' }), run('npm run gen', { moment: 'made', outcome: 'failed' }),
    run('make test', { outcome: 'failed' }), run('make lint'), run('golangci-lint', { outcome: 'impossible' }), under('make slow'),
  ]);
  expect(rows()).toEqual([
    'npm run gen Failed', 'make test Failed', 'golangci-lint Error', 'make check Stopped', 'make slow Running', 'make lint Passed',
  ]);
});

test('a line names its repository when there are several, and its moment when the same ran at two', async () => {
  openWorkspace('one', ['/srv/app', '/srv/web']);
  await open([run('make test'), run('make test', { folder: '/srv/web' }), run('make test', { id: 'landed', moment: 'landing' }), run('Look for leaks', { kind: 'instruction', folder: '' })]);
  expect(rows()).toEqual(['4 passed']);
  await press('4 passed');
  expect(rows().slice(1)).toEqual(['app make test When the agent is done Passed', 'web make test Passed', 'Look for leaks Passed', 'app make test Before the merge Passed']);
});

test('what an agent has worked on since is not called passed', async () => {
  const { store } = await open([run('make test')], { status: 'in_progress', steps: [step(at('09:50'), { outcome: 'done' }), step(at('10:05'))] });
  const now = async (over: Partial<TaskRecord>) => {
    store.put(aTask({ id: 't1', hooks: [run('make test')], ...over }));
    await settle();
    return rows()[0].replace('make test ', '');
  };
  expect(rows()).toEqual(['make test Outdated']);
  const done = step(at('10:05'), { outcome: 'done' });
  expect(await now({ status: 'waiting', steps: [done] })).toBe('Passed');
  expect(await now({ status: 'waiting', steps: [done], failure_category: 'stopped' })).toBe('Outdated');
  expect(await now({ status: 'waiting', steps: [done, step(at('10:06'), { agent: 'hook-look' })], failure_category: 'stopped' })).toBe('Passed'); // only the look was stopped
  expect(await now({ status: 'in_progress', steps: [step(at('09:50'), { outcome: 'done' }), step(at('10:02'), { agent: 'hook-look' })] })).toBe('Passed');
  // Those before the merge look again only then.
  expect(await now({ status: 'waiting', steps: [done], hooks: [run('make test', { moment: 'landing', outcome: 'failed' })] })).toBe('Outdated');
});

test('a press on a line opens what the command prints, while it runs too', async () => {
  const { store } = await open([under('make test')], { status: 'in_progress' });
  expect(FakeStream.all).toEqual([]);
  await press(/^make test/);
  expect(shown()).toEqual(['No output yet.']);
  outputOf('make-test').print('ok one\n');
  await expect.poll(shown).toEqual(['ok one']);
  outputOf('make-test').print('--- FAIL: TestTwo\n');
  outputOf('make-test').end();
  store.put(aTask({ id: 't1', status: 'waiting', hooks: [run('make test', { outcome: 'failed' })] }));
  await expect.poll(shown).toEqual(['ok one --- FAIL: TestTwo Rerun']);
});

test('it can run again once the task waits, and what is open follows', async () => {
  const { server, store } = await open([run('make test', { outcome: 'failed' }), run('make check', { moment: 'landing' })], {}, { [AGAIN]: { status: 'running' } });
  await press(/^make test/);
  await press('Rerun');
  expect(server.sent(AGAIN)).toHaveLength(1);
  store.put(aTask({ id: 't1', status: 'in_progress', hooks: [{ ...under('make test'), id: 'second' }] }));
  await settle();
  expect(() => control('Rerun')).toThrow();
  outputOf('second').print('ok');
  await expect.poll(shown).toEqual(['ok']);
});

test('what cannot run again has no button, and one that was refused says why', async () => {
  await open([run('make test'), run('make check', { moment: 'landing' })], {}, { 'GET /tasks/{id}/hooks/{run}/output': new Response(''), [AGAIN]: new Refusal(409, 'The task is not waiting.') });
  await press('2 passed');
  await press(/^make check/);
  await expect.poll(() => shown().at(-1)).toBe('No output.');
  expect(() => control('Rerun')).toThrow();
  await press(/^make test/);
  await press('Rerun');
  expect(useToastStore().toasts.map((t) => t.message)).toEqual(['The hook was not started. The task is not waiting.']);
});

test('what has run after the merge can run again once it has ended', async () => {
  const deploy = (over: Partial<HookRun> = {}) => run('make deploy', { moment: 'landed', outcome: 'failed', ...over });
  const call = 'POST /tasks/t1/hooks/make-deploy/again';
  const { server, store } = await open([deploy(), run('make announce', { moment: 'landed', queued: true, outcome: undefined, ended: undefined })], { status: 'done' }, { [call]: { status: 'running' } });
  expect(rows()).toEqual(['make deploy Failed', 'make announce Queued']);
  await press(/^make deploy/);
  await press('Rerun');
  expect(server.sent(call)).toHaveLength(1);
  store.put(aTask({ id: 't1', status: 'done', hooks: [deploy({ outcome: undefined, ended: undefined })] }));
  await settle();
  expect(rows()).toEqual(['make deploy Running']);
  expect(() => control('Rerun')).toThrow();
});

test('a test of an earlier version is what came of it, and cannot run again', async () => {
  await open([run('Test', { of: 'test', kind: 'instruction', outcome: 'failed', answers: [{ turn: 1, outcome: 'failed' }] })]);
  expect(rows()).toEqual(['Test Failed']);
  await press(/^Test/);
  outputOf('Test', '?answer=0').print('The report of the agent is in the history of the task.');
  await expect.poll(shown).toEqual(['The report of the agent is in the history of the task.']);
});

test('the answer of an agent is text, and those of several have who gave them', async () => {
  const ask = { kind: 'instruction', outcome: 'failed' } as const;
  await open([
    run('Look for leaks', { ...ask, answers: [{ turn: 2, model: 'claude', outcome: 'failed' }] }),
    run('Look twice', { ...ask, answers: [{ turn: 3, model: 'claude', outcome: 'passed' }, { turn: 4, model: 'codex', outcome: 'failed' }] }),
    { ...under('Look now'), kind: 'instruction' },
  ]);
  expect(document.querySelectorAll('summary')).toHaveLength(2); // one has nothing to open yet
  await press(/^Look for leaks/);
  outputOf('Look-for-leaks', '?answer=0').print('It **leaks**.');
  outputOf('Look-for-leaks', '?answer=0').end();
  await expect.poll(shown).toEqual(['It leaks . Rerun']);
  expect(document.querySelector('details[open] strong')?.textContent).toBe('leaks');
  await press(/^Look twice/);
  outputOf('Look-twice', '?answer=1').print('Two.');
  await expect.poll(() => shown()[1]).toMatch(/· Passed .*· Failed Two\. Rerun/);
});
