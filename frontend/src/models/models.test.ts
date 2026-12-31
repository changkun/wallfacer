import { describe, expect, it } from 'vitest';
import type { BoardRules } from '../api/types';
import { allReady, modelsOf, settingsWith } from '../../tests/models';
import { chosenModel, foundModels, isReady, logoOf, modelName, modelOfTask, newestModels, readsAnyway, shortModelName } from './models';

const settings = settingsWith();

describe('the name of a model', () => {
  it('is that of the list, and of the account for its default one', () => {
    expect(['claude', 'opus', 'claude-opus-4-6', 'claude/opus', 'others'].map((m) => modelName(settings, m))).toEqual(['Claude', 'Opus', 'Opus 4.6', 'Opus', 'Other providers']);
  });

  it('is what was written for any other', () => {
    expect(['google/gemini-3', 'claude/mine', 'claude-opus-9', 'qwen3:32b'].map((m) => modelName(settings, m))).toEqual(['google/gemini-3', 'mine', 'Opus 9', 'qwen3:32b']);
  });

  it('is that of its level for the agent at latere.ai, also while that cannot work', () => {
    expect(['latere/quick', 'latere/thorough', 'latere/sustained', 'latere/anthropic/claude-opus-5.6'].map((m) => modelName(settings, m))).toEqual(['Quick', 'Thorough', 'Sustained', 'Opus 5.6']);
    expect(logoOf(settings, 'latere/thorough')).toBe('latere');
  });

  it('is without the program that was chosen for it, whose name is that of its default one', () => {
    expect(['pi:groq/kimi-k2', 'pi:ollama/qwen3:32b', 'claude:opus', 'opencode:'].map((m) => modelName(settings, m))).toEqual(['groq/kimi-k2', 'ollama/qwen3:32b', 'Opus', 'OpenCode']);
  });

  it('is short for one that an agent reports', () => {
    expect(['claude-opus-4-8[1m]', 'claude-haiku-4-5-20251001', 'claude-sonnet-4-6-20250101[1m]', 'claude-fable-5', 'anthropic/claude-opus-5.6', 'gpt-5-codex', ''].map(shortModelName))
      .toEqual(['Opus 4.8', 'Haiku 4.5', 'Sonnet 4.6', 'Fable 5', 'Opus 5.6', 'gpt-5-codex', '']);
  });
});

describe('the logo of a model', () => {
  it('is that of its account, and of its maker where the account has models of many', () => {
    expect(['claude', 'claude-opus-4-6', 'gpt-5', 'claude/mine', 'grok', 'grok/gpt-5', ''].map((m) => logoOf(settings, m))).toEqual(['claude', 'claude', 'openai', 'claude', 'grok', 'grok', 'claude']);
    expect(['pi:', 'opencode:groq/kimi-k2', 'pi:anthropic/claude-opus-9', 'codex:'].map((m) => logoOf(settings, m)), 'that of the program that was chosen').toEqual(['pi', 'opencode', 'pi', 'openai']);
    expect(['google/gemini-3', 'anthropic/claude-opus-9', 'ollama/llama', 'meta/llama-5', 'others', 'somebody/else'].map((m) => logoOf(settings, m))).toEqual(['gemini', 'claude', 'meta', 'meta', 'several', 'several']);
  });
});

describe('what is chosen', () => {
  it('is the account of a program that a task or a file names, and the program itself where an account has several', () => {
    expect([{ harness: 'codex' }, { harness: 'topos', model: 'opus' }, { harness: 'pi' }, { harness: 'pi', model: 'groq/kimi-k2' }, { model: 'pi:' }, {}].map((c) => chosenModel(settings, c)))
      .toEqual(['openai', 'topos:opus', 'pi:', 'pi:groq/kimi-k2', 'pi:', '']);
  });

  it('can be used while its program or its account can', () => {
    const now = settingsWith({ models: modelsOf('opencode', 'grok') });
    const can = (choices: string[]) => choices.filter((c) => isReady(now, c));
    expect(can(['opencode:', 'pi:', 'pi:groq/kimi-k2', 'groq/kimi-k2', 'grok', 'opus', 'claude/mine', 'my-model'])).toEqual(['opencode:', 'groq/kimi-k2', 'grok', 'my-model']);
    expect(isReady(null, 'opus')).toBe(true);
  });

  it('reads files anyway where its program does', () => {
    const all = { ...allReady(), models: allReady().models.map((a) => (a.account === 'others' ? { ...a, reads: undefined } : a)) }; // Pi is taken, which can do without
    expect(['opencode:', 'pi:', 'groq/kimi-k2', 'gpt-5', 'opus', ''].map((c) => readsAnyway(all, c))).toEqual([['OpenCode'], [], [], ['OpenAI'], [], ['OpenAI', 'Grok Build']]);
  });
});

describe('the first list', () => {
  const list = (chosen: string, of = settings) => newestModels(of, chosen).map((r) => [r.group ?? '', r.label, r.note ?? '']);
  const keys = (chosen: string) => newestModels(settings, chosen).map((r) => r.key);

  it('has the newest models of each program, the ways to the others, and what is not set up with the reason', () => {
    expect(list('')).toEqual([
      ['Claude Code', 'Opus', ''], ['Claude Code', 'Sonnet', ''], ['', 'Grok Build', ''], ['', 'OpenCode', ''], ['', 'Older', ''], ['', 'Latere', 'Not set up'], ['', 'Codex', 'Not set up'],
    ]);
    expect(newestModels(settings, '').at(-1)).toMatchObject({ disabled: true, why: expect.stringContaining('is not connected') });
  });

  it('names the program that runs them now', () => {
    const now = settingsWith({ models: modelsOf('codex', 'pi') });
    expect(list('', now)).toEqual([
      ['Pi', 'Opus', ''], ['Pi', 'Sonnet', ''], ['Codex', 'GPT-5', ''], ['', 'Pi', ''], ['', 'Older', ''], ['', 'Latere', 'Not set up'], ['', 'Grok Build', 'Not set up'],
    ]);
    expect(newestModels(now, '')[0]).toMatchObject({ key: 'opus', groupLogo: 'pi' });
  });

  it('names the account where Wallfacer runs them itself', () => {
    const now = settingsWith({ models: modelsOf('topos') });
    expect(list('', now).slice(0, 5)).toEqual([['Latere', 'Opus 5.6', ''], ['Latere', 'GPT-6.2 Sol', ''], ['Claude', 'Opus', ''], ['Claude', 'Sonnet', ''], ['OpenAI', 'GPT-5', '']]);
    expect(newestModels(now, '').map((r) => r.groupLogo).slice(0, 5)).toEqual(['latere', 'latere', 'claude', 'claude', 'openai']);
    const without = settingsWith({ models: modelsOf('topos').map((a) => ({ ...a, models: [] })) }); // the list has not come yet
    expect(newestModels(without, '')[0]).toMatchObject({ key: 'latere', label: 'Latere', logo: 'latere' });
  });

  it('has a row for each program of the other providers that is there, or one without any', () => {
    expect(list('', allReady()).slice(-3)).toEqual([['', 'OpenCode', ''], ['', 'Pi', ''], ['', 'Older', '']]);
    expect(list('', settingsWith({ models: modelsOf('claude') })).slice(-2)).toEqual([['', 'Grok Build', 'Not set up'], ['', 'Other providers', 'Not set up']]);
  });

  it('shows what is chosen at its program', () => {
    const others = (chosen: string) => list(chosen, allReady()).slice(-3, -1).map(([, label, note]) => [label, note]);
    expect(others('pi:groq/kimi-k2')).toEqual([['OpenCode', ''], ['Pi', 'groq/kimi-k2']]);
    expect(others('opencode:')).toEqual([['OpenCode', 'Default model'], ['Pi', '']]);
    expect(others('groq/kimi-k2'), 'the first one runs it').toEqual([['OpenCode', 'groq/kimi-k2'], ['Pi', '']]);
    expect(others('others')).toEqual([['OpenCode', 'Default model'], ['Pi', '']]);
  });

  it('has what is chosen, wherever it is from', () => {
    expect(keys('claude-opus-4-6').slice(0, 3)).toEqual(['opus', 'sonnet', 'claude-opus-4-6']);
    expect(keys('claude').slice(0, 3)).toEqual(['opus', 'sonnet', 'claude']);
    expect(keys('google/gemini-3').filter((k) => k === 'google/gemini-3')).toHaveLength(1);
    expect(keys('my-model')[0]).toBe('my-model');
  });

  it('leaves out nothing that the rules forbid, and says by whom', () => {
    const rules = { organization: 'Chess club', rules: { accounts: ['grok'] } } as BoardRules;
    expect(newestModels(settings, '', rules).filter((r) => r.disabled).map((r) => [r.label, r.note, r.why])).toEqual([
      ['Latere', 'Not allowed', 'Not allowed by Chess club'], ['Claude Code', 'Not allowed', 'Not allowed by Chess club'], ['Codex', 'Not allowed', 'Not allowed by Chess club'], ['Other providers', 'Not allowed', 'Not allowed by Chess club'],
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

  it('is found by the program and by the account', () => {
    const found = (words: string) => foundModels(allReady(), 'older', words).map((r) => r.key);
    expect([found('codex gpt'), found('openai gpt')]).toEqual([['gpt-5'], ['latere/openai/gpt-6.2-sol', 'gpt-5']]);
  });
});

describe('the list of a program', () => {
  const rows = (chosen: string, words = '') => foundModels(allReady(), 'pi:', words, chosen).map((r) => [r.key, r.label]);

  it('has its default model and what is chosen on it, and takes any name for it', () => {
    expect(rows('')).toEqual([['pi:', 'Default model']]);
    expect(rows('pi:groq/kimi-k2')).toEqual([['pi:', 'Default model'], ['pi:groq/kimi-k2', 'groq/kimi-k2']]);
    expect(rows('groq/kimi-k2'), 'which OpenCode runs').toEqual([['pi:', 'Default model']]);
    expect(rows('', 'z-ai/glm-6')).toEqual([['pi:z-ai/glm-6', 'Use “z-ai/glm-6”']]);
    expect(rows('pi:z-ai/glm-6', 'z-ai/glm-6')).toEqual([['pi:z-ai/glm-6', 'z-ai/glm-6']]);
  });

  it('marks what an older choice means', () => {
    expect(foundModels(allReady(), 'opencode:', '', 'others').map((r) => r.key)).toEqual(['others']);
    expect(foundModels(allReady(), 'opencode:', '', 'groq/kimi-k2').map((r) => r.key)).toEqual(['opencode:', 'groq/kimi-k2']);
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
    ['a program, on which the last run used a certain model', { model_override: 'pi:', environment: { model_name: 'groq/kimi-k2', sandbox: 'pi' } }, 'groq/kimi-k2'],
    ['the other providers, of which the last run used a certain model', { model_override: 'others', environment: { model_name: 'groq/kimi-k2', sandbox: 'pi' } }, 'groq/kimi-k2'],
    ['another program than that of the last run', { model_override: 'opencode:', environment: { model_name: 'groq/kimi-k2', sandbox: 'pi' } }, 'OpenCode'],
    ['another account than that of the last run', { model_override: 'grok', environment: ran }, 'Grok Build'],
    ['an account whose program did not say its model', { model_override: 'claude', environment: { model_name: '', sandbox: 'claude' } }, 'Claude'],
  ])('%s', (_, task, name) => {
    expect(modelName(settings, modelOfTask(settings, task))).toBe(name);
  });
});
