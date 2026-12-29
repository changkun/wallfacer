import { describe, expect, it } from 'vitest';
import { said, used } from '../../tests/chat';
import { createTurnReader, readTurn, sumUsage, withoutPromptMarks } from './turn';

const lines = (...events: unknown[]) => events.map((e) => JSON.stringify(e)).join('\n');
const result = (text = '', usage = {}) => ({ kind: 'result', text, usage });
const failed = (over = {}) => ({ kind: 'error', text: 'No credit left.', ...over });
const USAGE = { input_tokens: 10, output_tokens: 20, thinking_tokens: 15, cache_read_tokens: 30, cache_creation_tokens: 40, cost_usd: 0.5 };

describe('what an agent does', () => {
  it('becomes steps, an answer, the models and the cost', () => {
    const turn = readTurn(lines(
      { kind: 'system_init', model: 'claude-opus-4-8[1m]' }, said('I will look.'), used('Read', { file_path: '/w/a.go' }),
      said('It is fine.', 'claude-haiku-4-5'), result('It is fine.', USAGE),
    ));
    expect(turn.steps.map((r) => r.kind)).toEqual(['text', 'tool']);
    expect(turn).toMatchObject({ answer: 'It is fine.', failure: null, startedWith: 'claude-opus-4-8[1m]', model: 'claude-haiku-4-5' });
    expect(turn.usage).toEqual({ input: 10, output: 20, thought: 15, cacheRead: 30, cacheWrite: 40, cost: 0.5 });
  });

  it('is an answer too when only the last line has one', () => {
    expect(readTurn(lines(result('All done.'))).answer).toBe('All done.');
  });

  it('has no usage when none is reported', () => {
    expect(readTurn(lines(result('x'))).usage).toBeNull();
  });

  it('tells a failure with its cause, and not as a step', () => {
    const turn = readTurn(lines({ kind: 'error', code: 'agent_launch_failed', text: 'The agent could not start.', detail: 'opencode binary not resolved' }));
    expect(turn.steps).toEqual([]);
    expect(turn.answer).toBe('');
    expect(turn.failure).toEqual({ text: 'The agent could not start.', detail: 'opencode binary not resolved', notStarted: true });
  });

  it('has not failed when it goes on after a fault, or is asked a second time', () => {
    expect(readTurn(lines(failed(), said('Again.'), result('Again.')))).toMatchObject({ failure: null, complete: true });
    expect(readTurn(lines(failed(), { kind: 'system_init' }, said('Again.')))).toMatchObject({ failure: null, complete: false });
    expect(readTurn(lines(said('First.'), failed()))).toMatchObject({ failure: { text: 'No credit left.', detail: '', notStarted: false }, complete: true });
  });

  it('reads the same in pieces as in one', () => {
    const raw = lines(said('One'), used('Bash', { command: 'ls' }), said('Two ü'), result('', USAGE));
    const reader = createTurnReader();
    for (let i = 0; i < raw.length; i += 7) reader.push(raw.slice(i, i + 7));
    reader.end();
    expect(reader.read()).toEqual(readTurn(raw));
  });
});

describe('the marks around a new prompt', () => {
  it('are not shown', () => {
    expect(withoutPromptMarks('I made it clearer.\n<task-prompt>\nAdd a check.\n\nTest it.\n</task-prompt>\nAnything else?'))
      .toBe('I made it clearer.\n\nAdd a check.\n\nTest it.\n\nAnything else?');
  });
  it('are not shown while the prompt arrives', () => {
    expect(withoutPromptMarks('Here:\n<task-prompt>\nAdd a')).toBe('Here:\n\nAdd a');
  });
  it('are text where they are part of a line', () => {
    const text = 'I write it between <task-prompt> and </task-prompt>.';
    expect(withoutPromptMarks(text)).toBe(text);
  });
});

describe('the model of an answer', () => {
  it('is not the name that stands where no model has written', () => {
    const words = said('Invalid API key');
    expect(readTurn(lines({ ...words, model: 'claude-haiku-4-5' }, { ...words, model: '<synthetic>' })).model).toBe('claude-haiku-4-5');
    expect(readTurn(lines({ ...words, model: '<synthetic>' })).model).toBe('');
  });
});

describe('the cost of a chat', () => {
  it('is the sum of its answers, with the part of the input that was cached', () => {
    const one = { input: 10, output: 5, thought: 3, cacheRead: 30, cacheWrite: 1, cost: 0.25 };
    expect(sumUsage([one, null, one])).toEqual({ input: 20, output: 10, thought: 6, cacheRead: 60, cacheWrite: 2, cost: 0.5, answers: 2, cached: 0.75 });
    expect(sumUsage([]).cached).toBe(0);
  });
});
