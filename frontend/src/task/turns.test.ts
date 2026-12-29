import { expect, test } from 'vitest';
import type { SandboxActivity, StepRun } from '../api/types.gen';
import { agentOfTurn, costOfTurns } from './turns';

const step = (turn: number, agent: string): StepRun => ({ turn, agent, name: agent.toUpperCase() });
const spent = (turn: number, cost_usd: number, second: number, sub_agent: SandboxActivity = 'implementation') => ({
  turn, cost_usd, sub_agent, timestamp: new Date(second * 1000).toISOString(), input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_tokens: 0,
});

test('the agent of a turn has a name where more than one has worked', () => {
  const several = { steps: [step(1, 'a'), step(2, 'b'), step(3, 'a')] };
  expect([1, 2, 3, 4].map((turn) => agentOfTurn(several, turn))).toEqual(['A', 'B', 'A', '']);
  expect(agentOfTurn({ steps: [step(1, 'a'), step(2, 'a')] }, 1)).toBe('');
  expect([1, 2].map((turn) => agentOfTurn({ steps: [step(1, 'a'), step(2, 'hook-b')] }, turn))).toEqual(['', 'HOOK-B']);
  expect(agentOfTurn({}, 1)).toBe('');
});

test('what a turn cost leaves out an earlier attempt, and what is used beside the turns', () => {
  const all = [spent(1, 9, 10), spent(1, 0.5, 100), spent(1, 0.25, 110), spent(1, 9, 120, 'title'), spent(2, 0.125, 130, 'test'), spent(3, 0.5, 140, 'hook')];
  expect([...costOfTurns(all, 50_000)]).toEqual([[1, 0.75], [2, 0.125], [3, 0.5]]);
});
