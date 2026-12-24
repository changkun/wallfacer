import { describe, it, expect } from 'vitest';
import { actionsFor, canSync, mainActionFor } from './actions';

type T = Parameters<typeof actionsFor>[0];
const task = (over: Partial<T>): T => ({ status: 'backlog', archived: false, kind: 'task', session_id: null, ...over });

describe('actionsFor', () => {
  it('backlog → Plan, Start', () => {
    expect(actionsFor(task({ status: 'backlog' }))).toEqual(['plan', 'start']);
  });

  it('waiting with a session → Resume, Test, Done', () => {
    expect(actionsFor(task({ status: 'waiting', session_id: 's1' }))).toEqual(['resume', 'test', 'done']);
  });

  it('waiting without a session → Test, Done (no Resume)', () => {
    expect(actionsFor(task({ status: 'waiting', session_id: null }))).toEqual(['test', 'done']);
  });

  it('failed with a session → Resume, Retry', () => {
    expect(actionsFor(task({ status: 'failed', session_id: 's1' }))).toEqual(['resume', 'retry']);
  });

  it('failed without a session → Retry only', () => {
    expect(actionsFor(task({ status: 'failed', session_id: null }))).toEqual(['retry']);
  });

  it('done and cancelled → Retry', () => {
    expect(actionsFor(task({ status: 'done' }))).toEqual(['retry']);
    expect(actionsFor(task({ status: 'cancelled' }))).toEqual(['retry']);
  });

  it('in_progress / committing → no quick actions', () => {
    expect(actionsFor(task({ status: 'in_progress' }))).toEqual([]);
    expect(actionsFor(task({ status: 'committing' }))).toEqual([]);
  });

  it('routine and archived cards have no quick actions', () => {
    expect(actionsFor(task({ status: 'waiting', kind: 'routine', session_id: 's1' }))).toEqual([]);
    expect(actionsFor(task({ status: 'done', archived: true }))).toEqual([]);
  });
});

describe('canSync', () => {
  it('is for tasks whose working copy waits for a person', () => {
    expect(canSync(task({ status: 'waiting' }))).toBe(true);
    expect(canSync(task({ status: 'failed' }))).toBe(true);
    expect(canSync(task({ status: 'in_progress' }))).toBe(false);
    expect(canSync(task({ status: 'failed', archived: true }))).toBe(false);
  });
});

describe('mainActionFor', () => {
  it('names the forward transition per column', () => {
    expect(mainActionFor({ status: 'backlog', session_id: '' } as never)).toBe('start');
    expect(mainActionFor({ status: 'waiting', session_id: 's' } as never)).toBe('done');
    expect(mainActionFor({ status: 'failed', session_id: 's' } as never)).toBe('resume');
    expect(mainActionFor({ status: 'failed', session_id: '' } as never)).toBe('retry');
    expect(mainActionFor({ status: 'done', session_id: '' } as never)).toBe('retry');
  });
  it('is null when the card has no actions', () => {
    expect(mainActionFor({ status: 'in_progress', session_id: '' } as never)).toBeNull();
    expect(mainActionFor({ status: 'backlog', archived: true } as never)).toBeNull();
  });
});
