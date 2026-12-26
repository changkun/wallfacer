import { describe, expect, it } from 'vitest';
import { said, used } from '../../tests/chat';
import { createTurnReader, doing, readTurn, stepsInShort, sumUsage, withoutPromptMarks } from './turn';

const lines = (...events: unknown[]) => events.map((e) => JSON.stringify(e)).join('\n');
const result = (text = '', usage = {}) => ({ kind: 'result', text, usage });
const failed = (over = {}) => ({ kind: 'error', text: 'No credit left.', ...over });
const USAGE = { input_tokens: 10, output_tokens: 20, cache_read_tokens: 30, cache_creation_tokens: 40, cost_usd: 0.5 };

describe('what an agent does', () => {
  it('becomes steps, an answer, the models and the cost', () => {
    const turn = readTurn(lines(
      { kind: 'system_init', model: 'claude-opus-4-8[1m]' }, said('I will look.'), used('Read', { file_path: '/w/a.go' }),
      said('It is fine.', 'claude-haiku-4-5'), result('It is fine.', USAGE),
    ));
    expect(turn.steps.map((r) => r.kind)).toEqual(['text', 'tool']);
    expect(turn).toMatchObject({ answer: 'It is fine.', failure: null, startedWith: 'claude-opus-4-8[1m]', model: 'claude-haiku-4-5' });
    expect(turn.usage).toEqual({ input: 10, output: 20, cacheRead: 30, cacheWrite: 40, cost: 0.5 });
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

describe('the cost of a chat', () => {
  it('is the sum of its answers, with the part of the input that was cached', () => {
    const one = { input: 10, output: 5, cacheRead: 30, cacheWrite: 1, cost: 0.25 };
    expect(sumUsage([one, null, one])).toEqual({ input: 20, output: 10, cacheRead: 60, cacheWrite: 2, cost: 0.5, answers: 2, cached: 0.75 });
    expect(sumUsage([]).cached).toBe(0);
  });
});

describe('what the agent does now', () => {
  const now = (...events: unknown[]) => doing(readTurn(lines(...events)), 'Starting the agent');
  it('is one line', () => {
    expect(now()).toBe('Starting the agent');
    expect(now(used('Read', { file_path: '/w/token_03.go' }))).toBe('Reading token_03.go');
    expect(now(used('Bash', { command: 'go test', description: 'Run the tests' }))).toBe('Run the tests');
    expect(now(used('TodoWrite'))).toBe('Using TodoWrite');
    expect(now({ kind: 'thinking', text: 'hm' })).toBe('Thinking');
    expect(now(used('Read'), said('So'))).toBe('Writing the answer');
  });
  it('is told in short once it is done', () => {
    const steps = readTurn(lines(used('Read'), used('Read'), used('Edit'), said('x'), used('Bash'), used('Grep'), used('Glob'), said('y'))).steps;
    expect(stepsInShort(steps)).toBe('6 steps: Read ×2, Edit, Bash, Grep, …');
    expect(stepsInShort(steps.slice(0, 1))).toBe('1 step: Read');
  });
});
