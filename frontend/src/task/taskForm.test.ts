import { describe, expect, it } from 'vitest';
import { aKept } from '../../tests/files';
import { aTask } from '../../tests/task';
import { changesOf, creationOf, emptyForm, formOf, paragraphs, problemOf, type TaskForm } from './taskForm';

const form = (over: Partial<TaskForm> = {}): TaskForm => ({ ...emptyForm(), prompt: 'Greet', ...over });
const full: Partial<TaskForm> = {
  criteria: ' says hello ', tags: ['ui'], dependsOn: ['b'], harness: 'codex', model: ' gpt-5 ', minutes: 90, cost: 2.5,
};
const settings = {
  prompt: 'Greet', criteria: 'says hello', tags: ['ui'], sandbox: 'codex', model: 'gpt-5', budget: { minutes: 90, cost_usd: 2.5 },
};

describe('making', () => {
  it('a task sends everything in one request, and nothing that was left empty', () => {
    expect(creationOf(form())).toEqual({ path: '/tasks', body: { prompt: 'Greet' } });
    expect(creationOf(form(full))).toEqual({ path: '/tasks', body: { ...settings, depends_on: ['b'] } });
  });

  it('a task that may start later sends the moment', () => {
    const at = '2026-12-31T09:30';
    expect(creationOf(form({ begin: 'at', at })).body.scheduled_at).toBe(new Date(at).toISOString());
    expect(creationOf(form({ begin: 'manual', at })).body).not.toHaveProperty('scheduled_at');
  });

  it('several tasks gives each paragraph the same settings', () => {
    const { path, body } = creationOf(form({ prompt: 'One\nmore\n\n \nTwo\n', split: true, tags: ['ui'] }));
    expect(path).toBe('/tasks/batch');
    expect(body.tasks).toEqual([
      { prompt: 'One\nmore', tags: ['ui'] }, { prompt: 'Two', tags: ['ui'] },
    ]);
  });

  it('a prompt with one paragraph is one task, also when several were wanted', () => {
    expect(creationOf(form({ prompt: 'One\nmore\n', split: true }))).toMatchObject({ path: '/tasks', body: { prompt: 'One\nmore' } });
  });

  it('a routine keeps every setting that a routine can have', () => {
    expect(creationOf(form({ ...full, begin: 'repeat', daily: null, every: 30, split: true }))).toEqual({
      path: '/routines', body: { ...settings, interval_minutes: 30 },
    });
    const daily = { at: '08:30', days: [1, 5], zone: 'Europe/Berlin' };
    expect(creationOf(form({ begin: 'repeat', daily, files: [aKept('f1', 'list.txt')] })).body).toEqual({ prompt: 'Greet', files: ['f1'], daily });
  });
});

describe('changing', () => {
  const task = aTask({
    prompt: 'Greet', tags: ['ui'], depends_on: ['b'], scheduled_at: '2026-12-31T09:30:20Z', budget: { minutes: 60, cost_usd: 2, tokens: 1000 }, sandbox: 'codex',
  });

  it('sends nothing while nothing has changed', () => {
    expect(changesOf(formOf(task), formOf(task))).toEqual({});
  });

  it('begins with the model that the task has', () => {
    expect(formOf(aTask({ model_override: 'opus' })).model).toBe('opus');
  });

  it('begins with the workflow of the task, also when it is not the one for new tasks', () => {
    const before = formOf(aTask({ flow_id: 'crew' }));
    expect(before.workflow).toBe('crew');
    expect(changesOf(before, { ...before, workflow: 'agent/scout' })).toEqual({ flow: 'agent/scout' });
    expect(formOf(aTask()).workflow).toBe('implement');
  });

  it('sends the budget as a whole, with the tokens that a request has given it', () => {
    expect(changesOf(formOf(task), { ...formOf(task), minutes: 90 })).toEqual({ budget: { minutes: 90, cost_usd: 2, tokens: 1000 } });
  });

  it('can take a setting away again', () => {
    const before = formOf({ ...task, budget: { minutes: 60 } });
    const now: TaskForm = { ...before, begin: 'manual', minutes: '', model: 'opus', harness: '', tags: [], dependsOn: [] };
    expect(changesOf(before, now)).toEqual({ scheduled_at: null, budget: {}, model: 'opus', sandbox: '', tags: [], depends_on: [] });
  });
});

describe('a form that cannot be sent', () => {
  it('says why', () => {
    expect(problemOf(form())).toBe('');
    expect(problemOf(form({ prompt: ' \n' }))).toMatch(/Write what/);
    expect(problemOf(form({ begin: 'at' }))).toMatch(/day and the time/);
    expect(problemOf(form({ begin: 'repeat', daily: null, every: null }))).toMatch(/how often/);
    expect(problemOf(form({ begin: 'repeat', daily: { at: '', zone: 'UTC' } }))).toMatch(/the time/);
    expect(problemOf(form({ prompt: 'a\n\n'.repeat(51), split: true }))).toMatch(/At most 50/);
    expect(problemOf(form({ cost: -1 }))).toMatch(/below zero/);
    expect(problemOf(form({ minutes: 1.5 }))).toMatch(/whole number/);
  });
});

it('cuts a text at empty lines', () => {
  expect(paragraphs('')).toEqual([]);
  expect(paragraphs('\n\na\n\t\n\n  b\nc  ')).toEqual(['a', 'b\nc']);
});
