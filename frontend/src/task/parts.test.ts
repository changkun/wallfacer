// A task that its agent has split into parts, from the board to one of the parts and back. The
// parts come over the stream of the board, as the server sends them.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import { createWebHistory, RouterView } from 'vue-router';
import { control, FakeStream, field, key, openWorkspace, press, serve, settle, show, stores, textsIn, wordsOf } from '../../tests/page';
import { settingsWith } from '../../tests/models';
import { aTask, historyOf } from '../../tests/task';
import type { Task } from '../api/types';
import type { HookRun } from '../api/types.gen';
import BoardPage from '../board/BoardPage.vue';
import { useLiveTasks } from '../shell/useLiveTasks';
import { useConfigStore } from '../stores/config';
import PageBar from '../ui/PageBar.vue';

const Console = defineComponent(() => {
  useLiveTasks();
  return () => [h(PageBar, { name: 'Board' }), h(RouterView)];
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
    expect(parts()).toEqual(['Done parse 59s', 'Running show Reviewing 3m 5s', 'Backlog export']);
    expect(actions()).toEqual(['Stop']);
    expect(says()).not.toContain('Three agents write the modules.');

    stream.send('part-updated', { ...show1, status: 'done', worked_ms: 90_000, hooks: [] });
    stream.send('task-updated', lead({ budget: { cost_usd: 1 }, parts: { all: 3, done: 2, going: 1, usage: used(0.3) } }));
    await settle();
    expect(says()).toContain('Parts 2 of 3');
    expect(says()).toContain('$0.34 of $1');
    expect(parts()[1]).toBe('Done show 1m 30s');
    await press('Stop');
    expect(server.sent('POST /tasks/lead/stop')).toHaveLength(1);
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
    expect(actions()).toEqual(['Stop']);
    expect(field('Message to the agent', page())).toBeTruthy();
    expect(wordsOf(back())).toBe('Dates');
    await key(document.body, 'Escape');
    await expect.poll(() => page()?.getAttribute('aria-label')).toBe('Dates');
    await key(document.body, 'Escape');
    await expect.poll(() => location.search).toBe('');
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
