import { describe, expect, it } from 'vitest';
import { settingsWith } from '../../tests/models';
import { modelName, modelOfTask, modelRows, shortModelName } from './models';

const settings = settingsWith();

describe('the name of a model', () => {
  it('is that of the list, and of the account for its default one', () => {
    expect(['claude', 'opus', 'claude-opus-4-6', 'claude/opus', 'others'].map((m) => modelName(settings, m))).toEqual(['Claude', 'Opus', 'Opus 4.6', 'Opus', 'Other providers']);
  });

  it('is what was written for any other', () => {
    expect(['google/gemini-3', 'claude/mine', 'claude-opus-9'].map((m) => modelName(settings, m))).toEqual(['google/gemini-3', 'mine', 'Opus 9']);
  });

  it('is short for one that an agent reports', () => {
    expect(['claude-opus-4-8[1m]', 'claude-haiku-4-5-20251001', 'claude-sonnet-4-6-20250101[1m]', 'claude-fable-5', 'gpt-5-codex', ''].map(shortModelName))
      .toEqual(['Opus 4.8', 'Haiku 4.5', 'Sonnet 4.6', 'Fable 5', 'gpt-5-codex', '']);
  });
});

describe('the list', () => {
  const keys = (words: string) => modelRows(settings, words).map((r) => r.key);

  it('has the models of the accounts that are ready, and the others with what they lack', () => {
    expect(keys('')).toEqual(['claude', 'opus', 'sonnet', 'claude-opus-4-6', 'openai', 'cursor', 'others']);
    expect(modelRows(settings, '').filter((r) => r.disabled).map((r) => r.hint)).toEqual([expect.stringContaining('is not connected')]);
  });

  it('is searched by every word, and ends with the name that was written', () => {
    expect(keys('claude 4.6')).toEqual(['claude-opus-4-6']);
    expect(keys('opus')).toEqual(['opus', 'claude-opus-4-6']);
    expect(keys('opu')).toEqual(['opus', 'claude-opus-4-6', 'opu']);
    expect(keys('google/gemini-3')).toEqual(['google/gemini-3']);
  });
});

describe('the model of a task', () => {
  const ran = { model_name: 'claude-opus-4-6', sandbox: 'claude' };
  it.each([
    ['nothing chosen and not run yet', {}, 'Claude'],
    ['nothing chosen', { environment: ran }, 'Opus 4.6'],
    ['a model', { model_override: 'sonnet', environment: ran }, 'Sonnet'],
    ['an account, of which the last run used a certain model', { model_override: 'claude', environment: ran }, 'Opus 4.6'],
    ['an account by the name of an earlier version', { sandbox: 'claude', environment: ran }, 'Opus 4.6'],
    ['another account than that of the last run', { model_override: 'cursor', environment: ran }, 'Cursor'],
    ['an account whose program did not say its model', { model_override: 'claude', environment: { model_name: '', sandbox: 'claude' } }, 'Claude'],
  ])('%s', (_, task, name) => {
    expect(modelName(settings, modelOfTask(settings, task))).toBe(name);
  });
});
