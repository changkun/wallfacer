import { beforeEach, expect, test } from 'vitest';
import { alerts, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, textsIn, windowIs, type Answers } from '../../tests/page';
import { atFoot, fieldAtFoot } from '../../tests/foot';
import { aTask } from '../../tests/task';
import type { Task } from '../api/types';
import { zoneHere } from '../lib/days';
import { time } from '../lib/format';
import { useTaskStore } from '../stores/tasks';
import { useNewTaskStore } from '../task/newTask';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import SchedulePage from '../schedule/SchedulePage.vue';

const clock = (hour: number, minute = 0) => time(new Date(2026, 0, 1, hour, minute).getTime());
/** In the middle of a minute, so that a slow machine reads the same. */
const inMinutes = (n: number) => new Date(Date.now() + n * 60_000 + 30_000).toISOString();
const aRoutine = (over: Partial<Task> = {}) => aTask({
  id: 'r1', kind: 'routine', title: 'Weekly cleanup', prompt: 'Remove what nobody uses.', routine_interval_seconds: 3600,
  routine_enabled: true, routine_spawn_flow: 'careful', routine_next_run: inMinutes(60), ...over,
});
const aRun = (id: string, over: Partial<Task> = {}) => aTask({ id, title: 'Weekly cleanup', status: 'done', tags: ['spawned-by:r1'], ...over });
const NO_EVENTS = { calendars: [], events: [], problems: [] };
const WORKFLOWS = [{ slug: 'implement', name: 'Implement', steps: [] }, { slug: 'careful', name: 'Careful work', steps: [] }];

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

async function open<Call extends string>(routines: Task[], answers?: Answers<Call>) {
  const server = serve({
    'GET /api/flows': WORKFLOWS, 'GET /api/agents': [], 'GET /api/config': {}, 'GET /api/schedule': NO_EVENTS, 'GET /routines/runs': { runs: [] }, 'PATCH /routines/r1': {}, 'PATCH /routines/r1/schedule': {},
    'POST /routines/r1/trigger': {}, 'POST /routines': {},
  }, answers);
  const tasks = useTaskStore();
  tasks.replace(routines);
  const page = await show(SchedulePage, { pinia, at: '/schedule?tab=routines' });
  return { ...page, server, tasks };
}
/** What a control in the form has opened. */
const panel = () => document.querySelector('[role="dialog"][aria-label="Schedule"]')!;
const dialog = () => document.querySelector('[role="dialog"]');
const dialogTitle = () => dialog()!.querySelector('h2')!.textContent!.trim();
const row = (name: string) => [...document.querySelectorAll('li')].find((el) => el.textContent!.includes(name))!;

test('a routine shows its name and when it runs, and its workflow where it is not the one of new tasks', async () => {
  openWorkspace('w1', ['/work/api']);
  await open([
    aRoutine(), aRoutine({ id: 'r2', title: '', prompt: 'Sum up the week\nfor everybody', routine_enabled: false, routine_spawn_flow: 'implement' }),
    aRoutine({ id: 'r3', title: 'Nightly', routine_spawn_flow: '' }), aTask({ title: 'An ordinary task' }),
  ]);
  expect(textsIn(row('Weekly cleanup'))).toBe('Weekly cleanup Careful work Every hour Has not run yet');
  expect(textsIn(row('Sum up the week'))).toBe('Sum up the week Every hour Has not run yet');
  expect(textsIn(row('Nightly'))).toBe('Nightly Every hour Has not run yet');
  expect(row('An ordinary task')).toBeUndefined();
  // The next time is in the tooltip: the agenda is where one looks for it.
  const more = (name: string) => row(name).querySelector<HTMLElement>('.routine__when')!.title;
  expect([more('Nightly'), more('Sum up the week')]).toEqual([expect.stringMatching(/^Every hour · Next run in 1h\n/), expect.stringMatching(/^Every hour · Paused/)]);
});

test('a routine shows what its last run brought, which leads to the task', async () => {
  const { tasks, router } = await open([
    aRoutine({ routine_last_fired_at: inMinutes(-30) }), aRun('t1', { status: 'waiting', created_at: inMinutes(-30) }), aRun('t2', { created_at: inMinutes(-90) }), aRun('t3', { created_at: inMinutes(-5), tags: ['spawned-by:r2'] }),
  ]);
  const brought = () => textsIn(document.querySelector('.routine__last')!);
  expect(brought()).toBe('1 task, waiting');
  expect(document.querySelector<HTMLElement>('.routine__last')!.title).toBe('Last run 29m ago');
  tasks.put(aRun('t1', { status: 'waiting', unchanged: true, created_at: inMinutes(-30) }));
  await settle();
  expect(brought()).toBe('No changes');
  // One that failed can have changed nothing too, which is not what there is to know.
  tasks.put(aRun('t1', { status: 'failed', unchanged: true, created_at: inMinutes(-30) }));
  await settle();
  expect(brought()).toBe('1 task, failed');
  await press('1 task, failed');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(router.currentRoute.value.query.task).toBe('t1');
});
test('routines are in the order of their names, and stay there when one is paused', async () => {
  const { tasks } = await open([
    aRoutine({ id: 'r2', title: 'Weekly report', created_at: '2026-01-01T00:00:00Z' }),
    aRoutine({ created_at: '2026-01-02T00:00:00Z' }),
    aRoutine({ id: 'r3', title: '', prompt: 'audit the dependencies', created_at: '2026-01-03T00:00:00Z' }),
  ]);
  const names = () => [...document.querySelectorAll('.routine')].map((li) => ['audit the dependencies', 'Weekly cleanup', 'Weekly report'].find((n) => li.textContent!.includes(n)));
  expect(names()).toEqual(['audit the dependencies', 'Weekly cleanup', 'Weekly report']);
  tasks.put(aRoutine({ created_at: '2026-01-02T00:00:00Z', routine_enabled: false, updated_at: '2026-02-01T00:00:00Z' }));
  await settle();
  expect(names()).toEqual(['audit the dependencies', 'Weekly cleanup', 'Weekly report']);
});

test('the list follows a routine that is changed or added elsewhere', async () => {
  const { tasks } = await open([]);
  expect(document.body.textContent).toContain('No routines yet');
  tasks.put(aRoutine());
  await settle();
  expect(control('Runs “Weekly cleanup” on schedule').getAttribute('aria-checked')).toBe('true');
  tasks.put(aRoutine({ routine_enabled: false }));
  await settle();
  expect(control('Runs “Weekly cleanup” on schedule').getAttribute('aria-checked')).toBe('false');
});

test('a list that could not be loaded is not called empty', async () => {
  serve({ 'GET /api/flows': WORKFLOWS, 'GET /api/agents': [], 'GET /api/schedule': NO_EVENTS, 'GET /routines/runs': { runs: [] }, 'GET /tasks': new Refusal(500, 'The disk is full.') });
  await useTaskStore().refresh();
  await show(SchedulePage, { pinia, at: '/schedule?tab=routines' });
  expect(alerts()[0]).toContain('The routines could not be loaded. The disk is full.');
  expect(document.body.textContent).not.toContain('No routines yet');
});

test('the switch pauses a routine and Run makes its task', async () => {
  const { server } = await open([aRoutine()]);
  await press('Runs “Weekly cleanup” on schedule');
  expect(server.sent('PATCH /routines/r1/schedule')).toEqual([{ enabled: false }]);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  await press('More for “Weekly cleanup”');
  await press('Run');
  expect(server.sent('POST /routines/r1/trigger')).toHaveLength(1);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

test('a routine has its last runs, and each leads to its task', async () => {
  const { tasks } = await open([aRoutine(), aRun('t1', { created_at: inMinutes(-90) }), aRun('t2', { status: 'failed', created_at: inMinutes(-30) }), aRun('t3', { tags: ['spawned-by:r2'] })]);
  await press('Weekly cleanup');
  const runs = () => [...document.querySelectorAll<HTMLAnchorElement>('section[aria-label="Runs"] a')].map((a) => a.getAttribute('href'));
  expect(runs()).toEqual(['/board?task=t2', '/board?task=t1']);
  for (let i = 4; i < 9; i++) tasks.put(aRun(`t${i}`, { created_at: inMinutes(-100 - i) }));
  await settle();
  expect(runs()).toHaveLength(5);
  await press('All 7 runs');
  expect(runs()).toHaveLength(7);
});

test('the notice of a run leads to its task', async () => {
  const { tasks, router } = await open([aRoutine(), aRun('t1')]);
  const runNow = async () => {
    await press('More for “Weekly cleanup”');
    await press('Run');
    return useToastStore().toasts.at(-1)!;
  };
  const first = await runNow();
  expect([first.message, first.action?.label]).toEqual(['Routine started.', 'Open task']);
  tasks.put(aRun('t2', { status: 'in_progress' }));
  first.action!.run();
  await settle();
  expect(router.currentRoute.value.fullPath).toBe('/board?task=t2');
});

test('a press anywhere on a routine opens it', async () => {
  await open([aRoutine()]);
  row('Weekly cleanup').querySelector<HTMLElement>('.routine__when')!.click();
  await settle();
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Edit routine');
});

test('a new routine is written in the window of a new task, which repeats', async () => {
  const { server } = await open([aRoutine()]);
  await press('New routine');
  expect(dialogTitle()).toBe('New routine');
  await fill(field('Prompt'), 'Look for three ideas.');
  await press('Add', dialog()!);
  expect(server.sent('POST /routines')).toEqual([expect.objectContaining({ prompt: 'Look for three ideas.', daily: { at: '09:00', days: [], zone: zoneHere() } })]);
  expect(dialog()).toBeNull();
});

test('a routine that was begun is a draft, and the next new task does not repeat', async () => {
  await open([aRoutine()]);
  await press('New routine');
  await fill(field('Prompt'), 'Look for three ideas.');
  await press('Close');
  expect([useNewTaskStore().form.prompt, useNewTaskStore().routine]).toEqual(['Look for three ideas.', false]);
  await press('New routine');
  expect([textIn(field('Prompt')), dialogTitle()]).toEqual(['Look for three ideas.', 'New routine']);
});

test('without routines there are examples, which leave the draft of a task as it was', async () => {
  const { server } = await open([]);
  useNewTaskStore().form.prompt = 'A task that was begun';
  const example = () => press(/^Check the dependencies/, document.querySelector('section[aria-label="Examples"]')!);
  await example();
  expect(textIn(field('Prompt'))).toMatch(/^Check the dependencies/);
  await press('Close');
  expect(useNewTaskStore().form.prompt).toBe('A task that was begun');
  await example();
  await press('Add', dialog()!);
  expect(server.sent('POST /routines')).toEqual([expect.objectContaining({ prompt: expect.stringMatching(/^Check the dependencies/) })]);
  expect(useNewTaskStore().form.prompt).toBe('A task that was begun');
});

test('a new routine is written at the foot of a phone', async () => {
  const { server } = await open([]);
  windowIs(390);
  await press('New routine');
  expect(document.querySelector('[role="dialog"]')!.classList.contains('is-sheet')).toBe(true);
  expect(fieldAtFoot()).toBe(field('Prompt'));
  await fill(field('Prompt'), 'Look for three ideas.');
  await press('Add routine', atFoot()[0]);
  expect(server.sent('POST /routines')).toHaveLength(1);
});

test('the prompt of a routine can be changed, and only what changed is sent', async () => {
  const { server } = await open([aRoutine({ tags: ['chore'] })]);
  await press('Weekly cleanup');
  // It keeps these, which the server does not change.
  expect(['Workflow', 'Tags: chore'].map((name) => control(name) as HTMLButtonElement).map((c) => [c.textContent, c.disabled])).toEqual([['Careful work', true], ['chore', true]]);
  await fill(field('Prompt'), 'Remove what nobody used for a year.');
  await press('Save');
  expect(server.sent('PATCH /routines/r1')).toEqual([{ prompt: 'Remove what nobody used for a year.' }]);
  expect(server.sent('PATCH /routines/r1/schedule')).toEqual([]);
});

test('an interval changed in the form goes to the schedule', async () => {
  const { server } = await open([aRoutine()]);
  await press('Weekly cleanup');
  await press('Schedule: Every hour');
  await press('Repeat every', panel());
  await press('Every day');
  await press('Save');
  expect(server.sent('PATCH /routines/r1')).toEqual([]);
  expect(server.sent('PATCH /routines/r1/schedule')).toEqual([{ interval_minutes: 1440 }]);
});

test('a routine that runs at a time of day says so, and is changed to other days and another time', async () => {
  const { server } = await open([aRoutine({ routine_daily: { at: '09:00', days: [1, 2, 3, 4, 5], zone: 'UTC' } })]);
  expect(row('Weekly cleanup').textContent).toContain(`Weekdays at ${clock(9)}`);
  await press('Weekly cleanup');
  await press(/^Schedule/);
  await fill(field('Time'), '07:15');
  await press('Friday', panel());
  expect(control(/^Schedule/).textContent).toContain(`Mon, Tue, Wed, Thu at ${clock(7, 15)}`);
  await press('Save');
  expect(server.sent('PATCH /routines/r1/schedule')).toEqual([{ daily: { at: '07:15', days: [1, 2, 3, 4], zone: 'UTC' } }]);
});

test('an interval takes the place of a time of day, which is there again when the choice is taken back', async () => {
  const { server } = await open([aRoutine({ routine_daily: { at: '07:30', days: [], zone: 'UTC' } })]);
  await press('Weekly cleanup');
  await press(/^Schedule/);
  await press('Interval');
  await press('Daily');
  expect(textIn(field('Time'))).toBe('07:30');
  await press('Interval');
  await press('Save');
  expect(server.sent('PATCH /routines/r1/schedule')).toEqual([{ interval_minutes: 60 }]);
});

test('the last day cannot be taken away', async () => {
  await open([aRoutine({ routine_daily: { at: '07:30', days: [1], zone: 'UTC' } })]);
  await press('Weekly cleanup');
  await press(/^Schedule/);
  await press('Monday');
  expect(control('Monday').getAttribute('aria-pressed')).toBe('true');
  await press('Tuesday');
  await press('Monday');
  expect(control(/^Schedule/).textContent).toContain(`Tue at ${clock(7, 30)}`);
});

test('a refused change stays in the dialog with its reason', async () => {
  await open([aRoutine()], { 'PATCH /routines/r1': new Refusal(404, 'This routine does not exist or was deleted.') });
  await press('Weekly cleanup');
  await fill(field('Name'), 'Yearly cleanup');
  await press('Save');
  expect(alerts()).toContain('The routine was not changed. This routine does not exist or was deleted.');
  expect(textIn(field('Name'))).toBe('Yearly cleanup');
});

test('closing the dialog asks before the changes are lost', async () => {
  await open([aRoutine()]);
  await press('Weekly cleanup');
  await fill(field('Name'), 'Other');
  const question = useDialogStore();
  await press('Close');
  expect(JSON.stringify(question.$state)).toContain('Discard changes?');
  expect(textIn(field('Name'))).toBe('Other');
});

test('it asks before the page is left with a routine that is changed', async () => {
  const { router } = await open([aRoutine()]);
  await press('Weekly cleanup');
  await fill(field('Name'), 'Three ideas');
  const leaving = router.push('/board');
  await settle();
  useDialogStore().dismiss();
  await leaving;
  expect(router.currentRoute.value.path).toBe('/schedule');
  expect(textIn(field('Name'))).toBe('Three ideas');
});
