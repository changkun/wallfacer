import { beforeEach, describe, expect, it, vi } from 'vitest';
import { Refusal, alerts, connection, gone, press, serve, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { ServerConfig } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import Toaster from '../ui/Toaster.vue';
import ArchivedTasks from './ArchivedTasks.vue';
import { useBoardStore } from './board';
import RoutineCard from './RoutineCard.vue';
import TrashDialog from './TrashDialog.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });
const says = () => document.body.textContent!.replace(/\s+/g, ' ');
const later = async (check: () => void) => { await vi.waitFor(check, { timeout: 1500 }); await settle(); };

describe('the archive', () => {
  const old = (n: number) => aTask({ id: `z${n}`, title: `Old ${n}`, status: 'done', archived: true });
  const opened = (answer: unknown) => {
    const server = serve({ 'GET /api/tasks': answer });
    return { asked: () => server.calls.filter((c) => c.call === 'GET /api/tasks').map((c) => c.query) };
  };

  it('is loaded once it is opened, and in pages', async () => {
    const server = opened((_: never, url: URL) => (url.searchParams.get('before')
      ? { tasks: [old(2)], next: '', total: 2 } : { tasks: [old(1)], next: 'p1', total: 2 }));
    await show(ArchivedTasks, { pinia });
    expect(server.asked()).toEqual([]);
    await press('Archived tasks');
    await later(() => expect(says()).toContain('Old 1'));
    expect(says()).toContain('Archived tasks · 2');
    await press('Show more (1 task left)');
    expect(says()).toMatch(/Old 1.*Old 2/);
    expect(server.asked()).toEqual([{ archived: 'true', limit: '25' }, { archived: 'true', limit: '25', before: 'p1' }]);
  });

  it('shows nothing that was asked for in another workspace', async () => {
    useConfigStore().server = { workspace_id: 'one' } as ServerConfig;
    let answer!: (page: unknown) => void;
    opened(() => new Promise((resolve) => { answer = resolve; }));
    await show(ArchivedTasks, { pinia });
    await press('Archived tasks');
    await later(() => expect(answer).toBeTruthy());
    useConfigStore().server = { workspace_id: 'two' } as ServerConfig;
    await settle();
    answer({ tasks: [old(1)], next: '', total: 1 });
    await settle();
    expect(says()).not.toContain('Old 1');
  });

  it('follows the filter of the board and the tasks that enter it', async () => {
    const server = opened({ tasks: null, next: '', total: 0 });
    await show(ArchivedTasks, { pinia });
    await press('Archived tasks');
    await later(() => expect(says()).toContain('No task is archived.'));
    useBoardStore().filter = '#ui';
    await later(() => expect(server.asked().at(-1)).toEqual({ archived: 'true', limit: '25', q: '#ui' }));
    expect(says()).toContain('No archived task matches the filter.');
    useTaskStore().put(aTask({ id: 'n' }));
    useTaskStore().put(aTask({ id: 'n', archived: true }));
    await later(() => expect(server.asked()).toHaveLength(3));
  });

  it('says why it cannot be loaded, and tries again', async () => {
    let up = false;
    opened(() => (up ? { tasks: [old(1)], next: '', total: 1 } : new Refusal(500, 'The disk is full.')));
    await show(ArchivedTasks, { pinia });
    await press('Archived tasks');
    await later(() => expect(alerts().join()).toContain('The archive could not be loaded. The disk is full.'));
    up = true;
    await press('Try again');
    expect(says()).toContain('Old 1');
  });

  it('is loaded without a press when the server is back', async () => {
    let up = false;
    opened(() => (up ? { tasks: [old(1)], next: '', total: 1 } : gone()));
    await show(ArchivedTasks, { pinia });
    await connection('away');
    await press('Archived tasks');
    await later(() => expect(says()).toContain('The archive could not be loaded.'));
    expect(alerts()).toEqual([]);
    up = true;
    await connection('back');
    expect(says()).toContain('Old 1');
  });
});

describe('the trash', () => {
  const day = 86_400_000;
  const at = (days: number) => new Date(Date.now() + days * day).toISOString();

  it('says when a task was deleted and until when it is kept, and puts it back', async () => {
    let deleted = [{ ...aTask({ id: 'd', title: 'Greet', updated_at: at(-30) }), deleted_at: at(-2), purge_at: at(5.01) }];
    const server = serve({
      'GET /api/tasks/deleted': () => deleted,
      'PATCH /api/tasks/d': () => { deleted = []; return aTask({ id: 'd', title: 'Greet' }); },
    });
    await show({ components: { TrashDialog, Toaster }, template: '<TrashDialog open /><Toaster />' }, { pinia });
    expect(says()).toMatch(/Greet\s*Deleted 2d ago\s*·\s*gone for good in 5d/);
    await press('Restore “Greet”');
    expect(server.sent('PATCH /api/tasks/d')).toEqual([{ deleted: false }]);
    expect(says()).toContain('The trash is empty.');
    expect(says()).toContain('“Greet” is back on the board.');
    expect(useTaskStore().find('d')?.title).toBe('Greet');
  });

  it('is not empty when it cannot be loaded', async () => {
    serve({ 'GET /api/tasks/deleted': new Refusal(500, 'The disk is full.') });
    await show(TrashDialog, { pinia, props: { open: true } });
    expect(alerts().join()).toContain('The trash could not be loaded. The disk is full.');
    expect(says()).not.toContain('The trash is empty.');
  });
});

describe('a routine', () => {
  const routine = (over = {}) => aTask({
    id: 'r', title: 'Tidy up', kind: 'routine', routine_enabled: true, routine_interval_seconds: 3600, routine_next_run: new Date(Date.now() + 30.5 * 60_000).toISOString(), ...over,
  });

  it('says when it runs, and can be paused and run at once', async () => {
    const server = serve({ 'PATCH /api/routines/r/schedule': routine({ routine_enabled: false }), 'POST /api/routines/r/trigger': { queued: true } });
    await show(RoutineCard, { pinia, props: { task: routine() } });
    expect(says()).toContain('in 30m');
    await press('Runs “Tidy up” on schedule');
    expect(server.sent('PATCH /api/routines/r/schedule')).toEqual([{ enabled: false }]);
    await press('Run now');
    expect(server.calls.map((c) => c.call)).toContain('POST /api/routines/r/trigger');
  });
});
