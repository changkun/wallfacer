import { beforeEach, describe, expect, it } from 'vitest';
import { Refusal, serve, settle, stores } from '../../tests/page';
import type { Task } from '../api/types';
import { aTask } from '../../tests/task';
import { useTaskStore } from './tasks';

let tasks: ReturnType<typeof useTaskStore>;
beforeEach(() => {
  stores();
  tasks = useTaskStore();
});
const ids = () => tasks.tasks.map((t) => t.id).join(' ');

/** An answer that the test gives when it wants to. */
function later<T>() {
  let give!: (value: T) => void;
  const answer = new Promise<T>((resolve) => { give = resolve; });
  return { answer, give };
}

describe('the list', () => {
  it('follows the stream', () => {
    tasks.replace([aTask({ id: 'a' }), aTask({ id: 'b' })]);
    tasks.put(aTask({ id: 'b', title: 'Named' }));
    tasks.put(aTask({ id: 'c' }));
    tasks.remove('a');
    expect(ids()).toBe('b c');
    expect(tasks.find('b')?.title).toBe('Named');
    expect(tasks.find('a')).toBeNull();
    expect(tasks.find('x')).toBeUndefined();
  });

  it('lets an archived task go, and still knows it', () => {
    tasks.replace([aTask({ id: 'a', status: 'done' })]);
    tasks.put(aTask({ id: 'a', status: 'done', archived: true }));
    expect(ids()).toBe('');
    expect(tasks.find('a')?.archived).toBe(true);
    tasks.put(aTask({ id: 'a', status: 'done' }));
    expect(ids()).toBe('a');
  });

  it('says why it could not be loaded, and keeps what it has', async () => {
    tasks.replace([aTask({ id: 'a' })]);
    serve({ 'GET /api/tasks': new Refusal(500, 'The disk is gone.') });
    await tasks.refresh();
    expect(tasks.error).toBe('The disk is gone.');
    expect(ids()).toBe('a');
  });

  it('takes what the stream brought over an older answer', async () => {
    const { answer, give } = later<unknown>();
    serve({ 'GET /api/tasks': () => answer });
    tasks.replace([aTask({ id: 'a' }), aTask({ id: 'gone' })]);
    const done = tasks.refresh();
    tasks.put(aTask({ id: 'a', status: 'in_progress' }));
    tasks.put(aTask({ id: 'new' }));
    tasks.remove('gone');
    give([aTask({ id: 'a' }), aTask({ id: 'gone' }), aTask({ id: 'other' })]);
    await done;
    expect(ids()).toBe('other a new');
    expect(tasks.find('a')?.status).toBe('in_progress');
  });

  it('drops the answer of a workspace that is no longer open', async () => {
    const { answer, give } = later<unknown>();
    serve({ 'GET /api/tasks': () => answer });
    const done = tasks.refresh();
    tasks.clear();
    give([aTask({ id: 'a' })]);
    await done;
    expect(ids()).toBe('');
    expect(tasks.loaded).toBe(false);
  });
});

describe('a task that is asked for', () => {
  it('is loaded once when it is not in the list', async () => {
    const server = serve({ 'GET /api/tasks/old': aTask({ id: 'old', archived: true, status: 'done' }) });
    const [one, two] = await Promise.all([tasks.load('old'), tasks.load('old')]);
    await tasks.load('old');
    expect(one).toEqual(two);
    expect(server.calls).toHaveLength(1);
    expect(tasks.find('old')?.status).toBe('done');
    expect(ids()).toBe('');
  });

  it('is null when there is none, and an error when the server fails', async () => {
    serve({ 'GET /api/tasks/x': new Refusal(404, 'No such task.'), 'GET /api/tasks/y': new Refusal(500, 'The disk is gone.') });
    expect(await tasks.load('x')).toBeNull();
    expect(tasks.find('x')).toBeNull();
    await expect(tasks.load('y')).rejects.toThrow('The disk is gone.');
    expect(tasks.find('y')).toBeUndefined();
  });

  it('keeps a newer state that the stream brought meanwhile', async () => {
    const { answer, give } = later<unknown>();
    serve({ 'GET /api/tasks/a': () => answer });
    const asked = tasks.load('a');
    tasks.put(aTask({ id: 'a', status: 'waiting' }));
    give(aTask({ id: 'a', status: 'in_progress' }));
    expect((await asked)?.status).toBe('waiting');
    expect(tasks.find('a')?.status).toBe('waiting');
  });

  it('is forgotten with the workspace', async () => {
    serve({ 'GET /api/tasks/old': aTask({ id: 'old', archived: true }) });
    await tasks.load('old');
    tasks.clear();
    await settle();
    expect(tasks.find('old')).toBeUndefined();
  });
});

describe('a request that answers with the task', () => {
  it('shows the answer at once', async () => {
    tasks.replace([aTask({ id: 'a' })]);
    await tasks.send('a', Promise.resolve(aTask({ id: 'a', status: 'in_progress' })));
    expect(tasks.find('a')?.status).toBe('in_progress');
  });

  it('does not show an answer that the stream has overtaken', async () => {
    tasks.replace([aTask({ id: 'a' })]);
    const { answer, give } = later<Task>();
    const sent = tasks.send('a', answer);
    tasks.put(aTask({ id: 'a', status: 'failed' }));
    give(aTask({ id: 'a', status: 'in_progress' }));
    await sent;
    expect(tasks.find('a')?.status).toBe('failed');
  });
});

describe('the archive and the trash', () => {
  it('says when a task has entered or left the archive', async () => {
    tasks.replace([aTask({ id: 'a', status: 'done' })]);
    tasks.put(aTask({ id: 'a', status: 'done', tags: ['x'] }));
    expect(tasks.archiveChanges).toBe(0);
    tasks.put(aTask({ id: 'a', status: 'done', archived: true }));
    expect(tasks.archiveChanges).toBe(1);
    tasks.put(aTask({ id: 'a', status: 'done', archived: false }));
    expect(tasks.archiveChanges).toBe(2);
    tasks.put(aTask({ id: 'a', status: 'done', archived: true }));
    tasks.remove('a');
    expect(tasks.archiveChanges).toBe(4);
  });

  it('is not changed by looking at an archived task', async () => {
    serve({ 'GET /api/tasks/old': aTask({ id: 'old', archived: true }) });
    await tasks.load('old');
    expect(tasks.archiveChanges).toBe(0);
  });

  it('keeps a deleted task off the board', async () => {
    serve({ 'GET /api/tasks/x': { ...aTask({ id: 'x' }), deleted_at: new Date().toISOString() } });
    expect((await tasks.load('x'))?.deleted_at).toBeTruthy();
    expect(ids()).toBe('');
    expect(tasks.find('x')?.deleted_at).toBeTruthy();
  });
});

it('counts the tasks at work, waiting and failed, and no routine', () => {
  tasks.replace([
    aTask({ id: '1', status: 'in_progress' }), aTask({ id: '2', status: 'committing' }), aTask({ id: '3', status: 'waiting' }),
    aTask({ id: '4', status: 'failed' }), aTask({ id: '5', status: 'failed', kind: 'routine' }), aTask({ id: '6' }),
  ]);
  expect(tasks.counts).toEqual({ running: 2, waiting: 1, failed: 1 });
});
