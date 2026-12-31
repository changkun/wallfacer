// A task that its agent has split into parts, from the board to one of the parts and back. The
// parts come over the stream of the board, as the server sends them.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import { createWebHistory, RouterView } from 'vue-router';
import { control, FakeStream, field, key, openWorkspace, press, serve, settle, show, stores, textsIn, windowIs, wordsOf } from '../../tests/page';
import { settingsWith } from '../../tests/models';
import { aTask, historyOf } from '../../tests/task';
import type { Task } from '../api/types';
import type { HookRun } from '../api/types.gen';
import BoardPage from '../board/BoardPage.vue';
import { useLiveTasks } from '../shell/useLiveTasks';
import { useConfigStore } from '../stores/config';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import PageBar from '../ui/PageBar.vue';

const Console = defineComponent(() => {
  useLiveTasks();
  return () => [h(PageBar, { name: 'Board' }), h(RouterView), h(ConfirmDialog)];
});

// The seconds are part of what is seen, so the clock stands still.
const NOW = Date.now();
const minutesAgo = (n: number) => new Date(NOW - n * 60_000 - 5000).toISOString();
const used = (cost_usd: number) => ({ ...aTask().usage, cost_usd });
const lead = (over: Partial<Task> = {}) => aTask({
  id: 'lead', title: 'Dates', status: 'waiting', turns: 1, session_id: 's', result: 'Three agents write the modules.', worktree_paths: { '/srv/app': '/copies/lead' },
  usage: used(0.04), worked_ms: 20_000, evidence: { nothing: true }, plan: [{ turn: 1, at: minutesAgo(3), added: ['parse', 'show', 'export'] }],
  steps: [{ agent: 'impl', name: 'Implementation', turn: 1, outcome: 'done' }], parts: { all: 3, done: 1, going: 1, usage: used(0.2), worked_ms: 60_000 }, ...over,
});
const part = (name: string, over: Partial<Task>) => aTask({ id: name, title: name, kind: 'part', part: { lead: 'lead', name }, ...over });
const parse = part('parse', { status: 'done', turns: 1, worked_ms: 59_000 });
const show1 = part('show', { status: 'in_progress', turns: 1, position: 1, started_at: minutesAgo(3), hooks: [{ id: 'r', kind: 'review', moment: 'done', name: 'Review', started: minutesAgo(1) }] as Task['hooks'] });
const last = part('export', { position: 2, depends_on: ['parse', 'show'] });
const WHY = 'Parsing comes first, because the others use it.';

let pinia: ReturnType<typeof stores>;
let server: ReturnType<typeof serve>;
beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'], now: NOW });
  window.history.replaceState(null, '', '/');
  pinia = stores();
  openWorkspace();
  useConfigStore().server = settingsWith();
  server = serve({
    'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/evidence': { requirements: [] }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/comments': { threads: [] },
    'GET /tasks/{id}/oversight': { status: 'pending' }, 'GET /tasks/{id}/pr': { repositories: [], offered: false }, 'GET /tasks/{id}/shipping': { ways: [] },
    'GET /tasks/{id}/events': historyOf([]), 'POST /tasks/{id}/stop': new Response(null, { status: 204 }),
  });
});

afterEach(() => { vi.useRealTimers(); });

/** The board with a task and its parts, and the stream over which they change. */
async function board(task = lead(), parts = [last, show1, parse]) {
  const routes = [{ path: '/board', component: BoardPage }];
  await show(Console, { pinia, at: '/board', routes, history: createWebHistory() });
  const stream = FakeStream.of('/tasks/stream');
  stream.begin();
  stream.send('parts', parts);
  stream.send('snapshot', [task]);
  await settle();
  return stream;
}
const page = () => document.querySelector<HTMLElement>('.open-task')!;
const says = () => textsIn(page());
const back = () => document.querySelector<HTMLElement>('.topbar__over')!;
const actions = () => [...document.querySelectorAll('[aria-label="Actions"] button:not(.icon-btn)')].map(textsIn);
const parts = () => [...page().querySelectorAll('[aria-label="Parts"] li')].map(textsIn);
const cards = () => [...document.querySelectorAll('[data-task]')].map(textsIn);

describe('a task whose parts are at work', () => {
  it('is at work on the board, says how many are done, and is one card', async () => {
    await board();
    expect(cards()).toEqual(['Dates 1 of 3 parts · 3m']);
    expect(document.querySelector('[data-task]')!.closest('section')!.getAttribute('aria-label')).toMatch(/^In progress/);
  });

  it('lists them with what is done in each one, counts what they have used, and has nothing to merge yet', async () => {
    const stream = await board();
    await press('Dates');
    expect(says()).toContain('Running');
    expect(says()).toContain('1m $0.24');
    expect(parts()).toEqual(['parse Done 59s', 'show Reviewing 3m 5s', 'export Waits for show']);
    expect(actions()).toEqual(['Stop']);
    expect(says()).not.toContain('Three agents write the modules.');

    stream.send('part-updated', { ...show1, status: 'done', worked_ms: 90_000, hooks: [] });
    stream.send('task-updated', lead({ budget: { cost_usd: 1 }, parts: { all: 3, done: 2, going: 1, usage: used(0.3) } }));
    await settle();
    expect(says()).toContain('Parts 2 of 3 done');
    expect(says()).toContain('$0.34 of $1');
    expect(parts()[1]).toBe('show Done 1m 30s');
    await press('Stop');
    expect(server.sent('POST /tasks/lead/stop')).toHaveLength(1);
  });

  it('says why the work is split so, and has the cancelled ones in one line below the others, which keep their places', async () => {
    const plan = [{ turn: 1, at: minutesAgo(9), why: 'They are independent.' }, { turn: 2, at: minutesAgo(5), why: WHY }, { turn: 3, at: minutesAgo(3), changed: ['show'] }];
    const none = part('import', { status: 'cancelled', position: 0 });
    const stream = await board(lead({ plan }), [none, { ...last, status: 'waiting', worked_ms: 5000 }, { ...show1, status: 'failed', hooks: [] }, { ...parse, position: 3 }]);
    await press('Dates');
    expect(says()).toContain(`Parts 1 of 3 done ${WHY} show Failed export Blocked 5s parse Done 59s 1 cancelled import Cancelled`);
    expect(says()).not.toContain('They are independent.');
    expect(control('1 cancelled', page()).closest('details')!.open).toBe(false);
    stream.send('part-updated', { ...show1, hooks: [] });
    await settle();
    expect(parts()).toEqual(['show Running 3m 5s', 'export Blocked 5s', 'parse Done 59s']);
  });

  it('says of a part that nobody goes on with why that is', async () => {
    const held = { moment: 'made', folder: '/srv/app' } as unknown as Task['held_hooks'];
    await board(lead(), [{ ...last, depends_on: ['parse'] }, { ...show1, status: 'waiting', hooks: [], held_hooks: held }, parse, part('docs', { position: 3, depends_on: ['show', 'export'] }), part('site', { position: 4, depends_on: ['show'], failure_category: 'stopped' })]);
    await press('Dates');
    expect(parts()).toEqual(['parse Done 59s', 'show Hooks to allow', 'export Queued', 'docs Waits for show and export', 'site Stopped']);
  });

  it('is still at work until there is room for its agent to go on after them', async () => {
    const news = { inbox: [{ id: 'm', from: { kind: 'wallfacer' }, about: 'parts', text: 'All are done.', sent: minutesAgo(1) }] } as Partial<Task>;
    await board(lead({ parts: { all: 3, done: 3 }, evidence: { shown: 2 }, ...news }));
    expect(cards()).toEqual(['Dates 3 of 3 parts · 3m']);
    await press('Dates');
    expect(textsIn(page())).toContain('Running for 3m'); // since it started, as its card has it
    expect(actions()).toEqual(['Stop']);
  });

  it('says how far they are where its own agent stands otherwise', async () => {
    await board();
    await press('Dates');
    await press('Activity');
    expect(textsIn(page().querySelector('.work-line')!)).toMatch(/^1 of 3 parts 3m/);
  });

  it('waits for the person as soon as none of them goes on, and when it was stopped', async () => {
    const stream = await board();
    stream.send('task-updated', lead({ parts: { all: 3, done: 3 }, evidence: { shown: 2 }, result: 'All is written.' }));
    await settle();
    expect(cards()).toEqual(['Dates All is written. 2 of 2 <1m Merge']);
    await press('Dates');
    expect(says()).toContain('Waiting');
    expect(textsIn(control('Parts', page()))).toBe('Parts');
    stream.send('task-updated', lead({ failure_category: 'stopped' }));
    await settle();
    expect(says()).toContain('Waiting');
  });
});

describe('a part', () => {
  it('opens from its task, takes messages and can be stopped, and the way back leads to the task', async () => {
    await board();
    await press('Dates');
    await press(/show/, document.querySelector('[aria-label="Parts"]')!);
    expect(page().getAttribute('aria-label')).toBe('show');
    expect(actions()).toEqual([]);
    expect(field('Message to the agent', page())).toBeTruthy();
    expect(wordsOf(back())).toBe('Dates');
    await key(document.body, 'Escape');
    await expect.poll(() => page()?.getAttribute('aria-label')).toBe('Dates');
    await key(document.body, 'Escape');
    await expect.poll(() => location.search).toBe('');
  });

  it('has only one thing in its menu, which ends it once the person has agreed', async () => {
    await board();
    await press('Dates');
    await press(/show/, document.querySelector('[aria-label="Parts"]')!);
    await press('More actions', document.querySelector('[aria-label="Actions"]')!);
    expect([...document.querySelectorAll('[role="menuitem"]')].map(textsIn)).toEqual(['Stop part']);
    await press('Stop part');
    const asks = document.querySelector('[role="alertdialog"]')!;
    expect(textsIn(asks)).toContain('Stop part? No agent will work on “show”.');
    expect(server.sent('POST /tasks/show/stop')).toHaveLength(0);
    await press('Stop part', asks);
    expect(server.sent('POST /tasks/show/stop')).toEqual([{ wait: true }]);
  });

  it('has the name of its task beside the arrow on a phone, which leads back as well', async () => {
    windowIs(390);
    await board();
    await press('Dates');
    expect(document.querySelector('.topbar__to')).toBeNull();
    await press(/show/, document.querySelector('[aria-label="Parts"]')!);
    const beside = document.querySelector<HTMLElement>('.topbar__to')!;
    expect(beside.textContent).toBe('Dates');
    beside.click();
    await expect.poll(() => page()?.getAttribute('aria-label')).toBe('Dates');
  });

  it('belongs to the project of its task, and is not moved to another one', async () => {
    const stream = await board();
    stream.send('projects', [{ id: '', name: 'General' }, { id: 'p', name: 'Web' }]);
    await settle();
    await press('Dates');
    expect(textsIn(control('Details', page()).closest('details')!)).toContain('Project');
    await press(/show/, document.querySelector('[aria-label="Parts"]')!);
    expect(textsIn(control('Details', page()).closest('details')!)).not.toContain('Project');
  });

  it('repeats no check of its own, which the server refuses', async () => {
    const stopped: HookRun = { id: 'r', of: 'review', kind: 'review', moment: 'landing', name: 'Review', folder: '', trees: {}, outcome: 'impossible', started: minutesAgo(2), ended: minutesAgo(1) };
    await board(lead(), [{ ...show1, status: 'waiting', hooks: [stopped] }, parse, last]);
    await press('Dates');
    await press(/show/, document.querySelector('[aria-label="Parts"]')!);
    expect(says()).toContain('Review');
    expect(says()).not.toContain('Rerun');
  });

  it('has nothing left to do once it is done', async () => {
    await board();
    await press('Dates');
    await press(/parse/, document.querySelector('[aria-label="Parts"]')!);
    expect(actions()).toEqual([]);
    expect(page().querySelector('.open-task__reply')).toBeNull();
  });
});
