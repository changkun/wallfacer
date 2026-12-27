import { beforeEach, describe, expect, it } from 'vitest';
import { Refusal, alerts, serve, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import { useTaskStore } from '../stores/tasks';
import Toaster from '../ui/Toaster.vue';
import { useBoardStore } from './board';
import type { ColumnId } from './columns';

let board: ReturnType<typeof useBoardStore>;
let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  board = useBoardStore();
});
const shown = (id: ColumnId) => board.columns[id].shown.map((t) => t.id).join(' ');

describe('the columns', () => {
  it('hold every task by its state', () => {
    useTaskStore().replace((['backlog', 'in_progress', 'committing', 'waiting', 'failed', 'done', 'cancelled'] as const)
      .map((status) => aTask({ id: status, status })));
    expect([shown('backlog'), shown('progress'), shown('waiting')]).toEqual(['backlog', 'in_progress committing', 'waiting failed']);
    expect(board.columns.done.all).toHaveLength(2);
  });

  it('put the backlog in the order of the person, and what was finished last on top', () => {
    useTaskStore().replace([
      aTask({ id: 'b2', position: 2 }), aTask({ id: 'b1', position: 1 }),
      aTask({ id: 'old', status: 'done', updated_at: '2026-06-01T00:00:00Z' }),
      aTask({ id: 'new', status: 'cancelled', updated_at: '2026-06-26T00:00:00Z' }),
    ]);
    expect(shown('backlog')).toBe('b1 b2');
    expect(shown('done')).toBe('new old');
  });

  it('leave out the schedules that Wallfacer itself keeps', () => {
    useTaskStore().replace([aTask({ id: 'mine', kind: 'routine' }), aTask({ id: 'its', kind: 'routine', tags: ['system:ideation'] })]);
    expect(shown('backlog')).toBe('mine');
  });

  it('show what passes the filter and still know the rest', () => {
    useTaskStore().replace([aTask({ id: 'a', tags: ['ui'] }), aTask({ id: 'b', tags: ['Needs review'] })]);
    board.filterByTag('ui');
    expect(shown('backlog')).toBe('a');
    expect(board.columns.backlog.all).toHaveLength(2);
    board.filterByTag('Needs review');
    expect(shown('backlog')).toBe('b');
  });
});

describe('a task that is dropped in another place', () => {
  const backlog = () => ['a', 'b', 'c', 'd'].map((id, position) => aTask({ id, position, tags: id === 'b' ? [] : ['ui'] }));
  const all = () => board.columns.backlog.all.map((t) => t.id).join('');
  const drop = (id: string, order: string) => {
    const of = (one: string) => board.columns.backlog.all.find((c) => c.id === one)!;
    return board.drop(of(id), [...order].map(of));
  };
  const moves = (id: string) => ({ [`POST /tasks/${id}/move`]: () => aTask({ id, position: 9, tags: ['ui'] }) });

  it('moves in one step, and shows it before the server has answered', async () => {
    useTaskStore().replace(backlog());
    const server = serve(moves('a'));
    const done = drop('a', 'bcad');
    expect(all()).toBe('bcad');
    await done;
    expect(server.calls.map((c) => [c.call, c.body])).toEqual([['POST /tasks/a/move', { after: 'c' }]]);
  });

  it('can become the first', async () => {
    useTaskStore().replace(backlog());
    const server = serve(moves('d'));
    await drop('d', 'dabc');
    expect(server.sent('POST /tasks/d/move')).toEqual([{ after: null }]);
  });

  it('leaves the tasks that the filter hides where they are', async () => {
    useTaskStore().replace(backlog());
    board.filterByTag('ui');
    const server = serve({ ...moves('d'), ...moves('a') });
    void drop('d', 'adc');
    expect(all()).toBe('adbc');
    void drop('a', 'dac');
    expect(all()).toBe('dabc');
    await settle();
    expect([server.sent('POST /tasks/d/move'), server.sent('POST /tasks/a/move')]).toEqual([[{ after: 'a' }], [{ after: 'd' }]]);
  });

  it('goes back when the server refuses, and says so', async () => {
    useTaskStore().replace(backlog());
    serve({ 'POST /tasks/a/move': new Refusal(409, 'This one has left the backlog.'), 'GET /tasks': backlog() });
    await show(Toaster, { pinia });
    expect(await drop('a', 'bacd')).toBe(false);
    await settle();
    expect(all()).toBe('abcd');
    expect(alerts().join()).toContain('The task was not moved. This one has left the backlog.');
  });
});
