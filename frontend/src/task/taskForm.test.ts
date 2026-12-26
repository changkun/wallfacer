import { describe, expect, it } from 'vitest';
import { aKept } from '../../tests/files';
import { aTask } from '../../tests/task';
import { changesOf, creationOf, emptyForm, formOf, paragraphs, problemOf, type TaskForm } from './taskForm';

const form = (over: Partial<TaskForm> = {}): TaskForm => ({ ...emptyForm(), prompt: 'Greet', ...over });
const full: Partial<TaskForm> = {
  criteria: ' says hello ', tags: ['ui'], dependsOn: ['b'], harness: 'codex', model: ' gpt-5 ', timeout: 90, maxCost: 2.5, maxTokens: 1000,
};
const settings = {
  prompt: 'Greet', criteria: 'says hello', tags: ['ui'], sandbox: 'codex', model: 'gpt-5', timeout: 90, max_cost_usd: 2.5, max_input_tokens: 1000,
};

describe('making', () => {
  it('a task sends everything in one request, and nothing that was left empty', () => {
    expect(creationOf(form())).toEqual({ path: '/tasks', body: { prompt: 'Greet', flow: 'implement' } });
    expect(creationOf(form(full))).toEqual({ path: '/tasks', body: { ...settings, flow: 'implement', depends_on: ['b'] } });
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
      { prompt: 'One\nmore', tags: ['ui'], flow: 'implement' }, { prompt: 'Two', tags: ['ui'], flow: 'implement' },
    ]);
  });

  it('a routine keeps every setting that a routine can have', () => {
    expect(creationOf(form({ ...full, begin: 'repeat', daily: null, every: 30, split: true }))).toEqual({
      path: '/routines', body: { ...settings, interval_minutes: 30, spawn_flow: 'implement' },
    });
    const daily = { at: '08:30', days: [1, 5], zone: 'Europe/Berlin' };
    expect(creationOf(form({ begin: 'repeat', daily, files: [aKept('f1', 'list.txt')] })).body).toEqual({ prompt: 'Greet', files: ['f1'], daily, spawn_flow: 'implement' });
  });
});

describe('changing', () => {
  const task = aTask({
    prompt: 'Greet', timeout: 60, tags: ['ui'], depends_on: ['b'], scheduled_at: '2026-12-31T09:30:20Z', max_cost_usd: 2, sandbox: 'codex',
  });

  it('sends nothing while nothing has changed', () => {
    expect(changesOf(formOf(task), formOf(task))).toEqual({});
  });

  it('begins with the model that the task has', () => {
    expect(formOf(aTask({ model_override: 'opus' })).model).toBe('opus');
  });

  it('sends the timeout in the minutes it is kept in', () => {
    expect(formOf(task).timeout).toBe(60);
    expect(changesOf(formOf(task), { ...formOf(task), timeout: 90 })).toEqual({ timeout: 90 });
  });

  it('can take a setting away again', () => {
    const now: TaskForm = { ...formOf(task), begin: 'manual', timeout: null, maxCost: '', model: 'opus', harness: '', tags: [], dependsOn: [] };
    expect(changesOf(formOf(task), now)).toEqual({ scheduled_at: null, timeout: 0, max_cost_usd: 0, model: 'opus', sandbox: '', tags: [], depends_on: [] });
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
    expect(problemOf(form({ maxCost: -1 }))).toMatch(/below zero/);
    expect(problemOf(form({ maxTokens: 1.5 }))).toMatch(/whole number/);
  });
});

it('cuts a text at empty lines', () => {
  expect(paragraphs('')).toEqual([]);
  expect(paragraphs('\n\na\n\t\n\n  b\nc  ')).toEqual(['a', 'b\nc']);
});
