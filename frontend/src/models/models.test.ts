import { describe, expect, it } from 'vitest';
import type { BoardRules } from '../api/types';
import { settingsWith } from '../../tests/models';
import { foundModels, logoOf, modelName, modelOfTask, newestModels, shortModelName } from './models';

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

describe('the logo of a model', () => {
  it('is that of its account, and of its maker where the account has models of many', () => {
    expect(['claude', 'claude-opus-4-6', 'gpt-5', 'claude/mine', 'cursor', 'cursor/gpt-5', ''].map((m) => logoOf(settings, m))).toEqual(['claude', 'claude', 'openai', 'claude', 'cursor', 'cursor', 'claude']);
    expect(['google/gemini-3', 'anthropic/claude-opus-9', 'ollama/llama', 'meta/llama-5', 'others', 'somebody/else'].map((m) => logoOf(settings, m))).toEqual(['gemini', 'claude', 'meta', 'meta', 'several', 'several']);
  });
});

describe('the first list', () => {
  const keys = (chosen: string) => newestModels(settings, chosen).map((r) => r.key);

  it('has the newest models, the ways to the others, and what is not set up with the reason', () => {
    expect(newestModels(settings, '').map((r) => [r.group ?? '', r.label, r.note ?? ''])).toEqual([
      ['Claude', 'Opus', ''], ['Claude', 'Sonnet', ''], ['', 'Cursor', ''], ['', 'Other providers', ''], ['', 'Older versions', ''], ['', 'OpenAI', 'Not set up'],
    ]);
    expect(newestModels(settings, '').at(-1)).toMatchObject({ disabled: true, why: expect.stringContaining('is not connected') });
  });

  it('has what is chosen, wherever it is from', () => {
    expect(keys('claude-opus-4-6').slice(0, 3)).toEqual(['opus', 'sonnet', 'claude-opus-4-6']);
    expect(keys('claude').slice(0, 3)).toEqual(['opus', 'sonnet', 'claude']);
    expect(keys('google/gemini-3').filter((k) => k === 'google/gemini-3')).toHaveLength(1);
    expect(keys('my-model')[0]).toBe('my-model');
  });

  it('leaves out nothing that the rules forbid, and says by whom', () => {
    const rules = { organization: 'Chess club', rules: { accounts: ['cursor'] } } as BoardRules;
    expect(newestModels(settings, '', rules).filter((r) => r.disabled).map((r) => [r.label, r.note, r.why])).toEqual([
      ['Claude', 'Not allowed', 'Not allowed by Chess club'], ['OpenAI', 'Not allowed', 'Not allowed by Chess club'], ['Other providers', 'Not allowed', 'Not allowed by Chess club'],
    ]);
  });
});

describe('the list of older versions', () => {
  const keys = (words: string) => foundModels(settings, 'older', words).map((r) => r.key);

  it('is searched by every word, also for the newest, and ends with the name that was written', () => {
    expect(keys('')).toEqual(['claude', 'claude-opus-4-6']);
    expect(keys('claude 4.6')).toEqual(['claude-opus-4-6']);
    expect(keys('opus')).toEqual(['opus', 'claude-opus-4-6']);
    expect(keys('opu')).toEqual(['opus', 'claude-opus-4-6', 'opu']);
    expect(keys('google/gemini-3')).toEqual(['google/gemini-3']);
  });

  it('of the other providers takes any name', () => {
    expect(foundModels(settings, 'others', 'z-ai/glm-6')).toMatchObject([{ key: 'z-ai/glm-6', logo: 'zai' }]);
  });
});

describe('the model of a task', () => {
  const ran = { model_name: 'claude-opus-4-6', sandbox: 'claude' };
  it.each([
    ['nothing chosen and not run yet', {}, 'Claude'],
    ['nothing chosen', { environment: ran }, 'Opus 4.6'],
    ['a model', { model_override: 'sonnet', environment: ran }, 'Sonnet'],
    ['an account, of which the last run used a certain model', { model_override: 'claude', environment: ran }, 'Opus 4.6'],
    ['an account by the name of its program', { sandbox: 'claude', environment: ran }, 'Opus 4.6'],
    ['another account than that of the last run', { model_override: 'cursor', environment: ran }, 'Cursor'],
    ['an account whose program did not say its model', { model_override: 'claude', environment: { model_name: '', sandbox: 'claude' } }, 'Claude'],
  ])('%s', (_, task, name) => {
    expect(modelName(settings, modelOfTask(settings, task))).toBe(name);
  });
});
