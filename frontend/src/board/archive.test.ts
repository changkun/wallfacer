import { beforeEach, describe, expect, it, vi } from 'vitest';
import { alerts, connection, gone, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, wordsOf, type Answer } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { TaskPage } from '../api/types';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import Toaster from '../ui/Toaster.vue';
import ArchivedTasks from './ArchivedTasks.vue';
import { useBoardStore } from './board';
import RoutineCard from './RoutineCard.vue';
import TaskDialogs from '../task/TaskDialogs.vue';
import TrashDialog from './TrashDialog.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });
const says = () => document.body.textContent!.replace(/\s+/g, ' ');
const later = async (check: () => void) => { await vi.waitFor(check, { timeout: 1500 }); await settle(); };

describe('the archive', () => {
  const old = (n: number) => aTask({ id: `z${n}`, title: `Old ${n}`, status: 'done', archived: true });
  const opened = (answer: Answer<'GET /tasks/archived'>) => {
    const server = serve({ 'GET /tasks/archived': answer });
    return { asked: () => server.calls.filter((c) => c.call === 'GET /tasks/archived').map((c) => c.query) };
  };

  it('is loaded once it is opened, and in pages', async () => {
    const server = opened((_: never, url: URL) => (url.searchParams.get('before')
      ? { tasks: [old(2)], next: '', total: 2 } : { tasks: [old(1)], next: 'p1', total: 2 }));
    await show(ArchivedTasks, { pinia });
    expect(server.asked()).toEqual([]);
    await press('Archived');
    await later(() => expect(says()).toContain('Old 1'));
    expect(says()).toContain('Archived · 2');
    await press('More');
    expect(says()).toMatch(/Old 1.*Old 2/);
    expect(server.asked()).toEqual([{ limit: '25' }, { limit: '25', before: 'p1' }]);
  });

  it('shows nothing that was asked for in another workspace', async () => {
    openWorkspace();
    let answer!: (page: TaskPage) => void;
    opened(() => new Promise((resolve) => { answer = resolve; }));
    await show(ArchivedTasks, { pinia });
    await press('Archived');
    await later(() => expect(answer).toBeTruthy());
    openWorkspace('two');
    await settle();
    answer({ tasks: [old(1)], next: '', total: 1 });
    await settle();
    expect(says()).not.toContain('Old 1');
  });

  it('follows the filter of the board and the tasks that enter it', async () => {
    const server = opened({ tasks: [], next: '', total: 0 });
    await show(ArchivedTasks, { pinia });
    await press('Archived');
    await later(() => expect(says()).toContain('No archived tasks.'));
    useBoardStore().filter = '#ui';
    await later(() => expect(server.asked().at(-1)).toEqual({ limit: '25', q: '#ui' }));
    expect(says()).toContain('No matching archived tasks.');
    useTaskStore().put(aTask({ id: 'n' }));
    useTaskStore().put(aTask({ id: 'n', archived: true }));
    await later(() => expect(server.asked()).toHaveLength(3));
  });

  it('says why it cannot be loaded, and tries again', async () => {
    let up = false;
    opened(() => (up ? { tasks: [old(1)], next: '', total: 1 } : new Refusal(500, 'The disk is full.')));
    await show(ArchivedTasks, { pinia });
    await press('Archived');
    await later(() => expect(alerts().join()).toContain('Archived tasks could not be loaded. The disk is full.'));
    up = true;
    await press('Retry');
    expect(says()).toContain('Old 1');
  });

  it('is loaded without a press when the server is back', async () => {
    let up = false;
    opened(() => (up ? { tasks: [old(1)], next: '', total: 1 } : gone()));
    await show(ArchivedTasks, { pinia });
    await connection('away');
    await press('Archived');
    await later(() => expect(document.querySelector('[role="status"][aria-label="Loading"]')).not.toBeNull());
    expect(says()).not.toContain('could not be loaded');
    expect(alerts()).toEqual([]);
    up = true;
    await connection('back');
    expect(says()).toContain('Old 1');
  });
});

describe('what is over', () => {
  it('is in one place: the trash is opened beside the archive', async () => {
    await show(ArchivedTasks, { pinia });
    expect([...document.querySelectorAll('button')].map(wordsOf)).toEqual(['Archived', 'Trash']);
    await press('Trash');
    expect(useUiStore().showTrash).toBe(true);
  });
});

describe('the trash', () => {
  const day = 86_400_000;
  const at = (days: number) => new Date(Date.now() + days * day).toISOString();

  it('has one line for each task, with how long it is kept, and puts it back', async () => {
    let deleted = [{ ...aTask({ id: 'd', title: 'Greet', updated_at: at(-30) }), deleted_at: at(-2), purge_at: at(5.01) }];
    const server = serve({
      'GET /tasks/deleted': () => deleted,
      'PATCH /tasks/d': () => { deleted = []; return aTask({ id: 'd', title: 'Greet' }); },
    });
    await show({ components: { TrashDialog, Toaster }, template: '<TrashDialog open /><Toaster />' }, { pinia });
    expect([...document.querySelectorAll('[role="dialog"] li')].map(textsIn)).toEqual(['Greet 5d left Restore']);
    expect(document.querySelector<HTMLElement>('.row-meta')!.title).toMatch(/^Deleted .+\. Kept until .+/);
    await press('Restore “Greet”');
    expect(server.sent('PATCH /tasks/d')).toEqual([{ deleted: false }]);
    expect(says()).toContain('The trash is empty.');
    expect(says()).toContain('“Greet” was restored.');
    expect(useTaskStore().find('d')?.title).toBe('Greet');
  });

  it('is not empty when it cannot be loaded', async () => {
    serve({ 'GET /tasks/deleted': new Refusal(500, 'The disk is full.') });
    await show(TrashDialog, { pinia, props: { open: true } });
    expect(alerts().join()).toContain('The trash could not be loaded. The disk is full.');
    expect(says()).not.toContain('The trash is empty.');
  });
});

describe('a routine', () => {
  const routine = (over = {}) => aTask({
    id: 'r', title: 'Tidy up', kind: 'routine', routine_enabled: true, routine_interval_seconds: 3600, routine_next_run: new Date(Date.now() + 30.5 * 60_000).toISOString(), ...over,
  });

  it('says when it runs, and is run and paused in its menu alone', async () => {
    const server = serve({ 'PATCH /routines/r/schedule': { id: 'r', routine_enabled: false }, 'POST /routines/r/trigger': { queued: true } });
    const { host } = await show(RoutineCard, { pinia, props: { task: routine() } });
    // Once, with the rule as the tooltip.
    expect(document.querySelector('.task-card__state')!.textContent!.trim()).toBe('Next run in 30m');
    expect(document.querySelector('.task-notes > li')!.getAttribute('title')).toBe('Every hour. Has not run yet');
    expect([...host.querySelectorAll('button')].map((b) => b.getAttribute('aria-label'))).toEqual(['More for “Tidy up”']);
    await press('More for “Tidy up”');
    await press('Pause');
    expect(server.sent('PATCH /routines/r/schedule')).toEqual([{ enabled: false }]);
    await press('More for “Tidy up”');
    await press('Run');
    expect(server.calls.map((c) => c.call)).toContain('POST /routines/r/trigger');
  });

  it('goes on in its menu when it is paused, and its schedule is changed there', async () => {
    const server = serve({ 'PATCH /routines/r/schedule': { id: 'r', routine_enabled: true } });
    useTaskStore().replace([routine({ routine_enabled: false })]);
    const Both = { components: { RoutineCard, TaskDialogs }, setup: () => ({ task: useTaskStore().find('r') }), template: '<RoutineCard :task="task" /><TaskDialogs />' };
    await show(Both, { pinia });
    await press('More for “Tidy up”');
    await press('Resume');
    expect(server.sent('PATCH /routines/r/schedule')).toEqual([{ enabled: true }]);
    await press('More for “Tidy up”');
    await press('Edit');
    expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Edit routine');
  });
});
