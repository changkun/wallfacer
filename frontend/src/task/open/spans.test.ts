import { describe, expect, it } from 'vitest';
import type { SpanResult, TurnUsageRecord } from '../../api/types';
import { timelineOf } from './spans';

const T = Date.parse('2026-12-25T10:00:00Z');
const at = (s: number) => new Date(T + s * 1000).toISOString();
const span = (phase: string, label: string, from: number, to?: number): SpanResult => ({
  phase, label, started_at: at(from), ended_at: to === undefined ? '0001-01-01T00:00:00Z' : at(to), duration_ms: to === undefined ? 0 : (to - from) * 1000,
});
const spent = (turn: number, cost_usd: number, over: Partial<TurnUsageRecord> = {}): TurnUsageRecord => ({
  turn, timestamp: at(turn), input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_tokens: 0, cost_usd, ...over,
});
const idle = { now: T + 10_000_000, working: false, since: 0, agentOf: (_turn: number) => '' };
const shown = (spans: SpanResult[], around = idle, usage: TurnUsageRecord[] = []) => {
  const { steps, working } = timelineOf(spans, usage, around);
  return { steps: steps.map((s) => `${s.name}: ${s.offset / 1000}+${s.ms / 1000}`), working: working / 1000 };
};

describe('the time of a task', () => {
  it('names every step and leaves out what is inside another', () => {
    expect(shown([
      span('worktree_setup', 'worktree_setup', 0, 2), span('board_context', 'board_context_1', 2, 2), span('agent_turn', 'implementation_1', 2, 12),
      span('container_run', 'implementation', 2, 12), span('container_run', 'oversight', 12, 15), span('agent_turn', 'test_2', 15, 20),
      span('container_run', 'testing', 15, 20), span('commit', 'stage', 20, 21), span('commit', 'rebase_merge', 21, 22), span('commit', 'push_api', 22, 24),
    ])).toEqual({
      steps: ['Set up the working copy: 0+2', 'Turn 1: 2+10', 'Summary: 12+3', 'Turn 2, test: 15+5', 'Commit the changes: 20+1', 'Rebase and merge: 21+1', 'Push api: 22+2'],
      working: 24,
    });
  });

  it('leaves out the time in which nothing was done', () => {
    expect(shown([span('agent_turn', 'implementation_1', 0, 10), span('feedback_waiting', 'feedback_waiting', 10, 5000), span('agent_turn', 'implementation_2', 5000, 5020)]))
      .toEqual({ steps: ['Turn 1: 0+10', 'Turn 2: 10+20'], working: 30 });
  });

  it('draws steps that ran at the same time over each other', () => {
    expect(shown([span('agent_turn', 'agent_turn_1', 0, 10), span('agent_turn', 'agent_turn_2', 4, 16), span('agent_turn', 'agent_turn_3', 5, 6)]))
      .toEqual({ steps: ['Turn 1: 0+10', 'Turn 2: 4+12', 'Turn 3: 5+1'], working: 16 });
  });

  it('lets a step that is not over grow while something works on the task, and only then', () => {
    const open = [span('agent_turn', 'implementation_1', 0)];
    const running = timelineOf(open, [], { ...idle, now: T + 7000, working: true });
    expect(running.steps[0]).toMatchObject({ ms: 7000, running: true, broken: false });
    expect(timelineOf(open, [], idle).steps[0]).toMatchObject({ ms: 0, running: false, broken: true });
  });

  it('names the agent of a turn where there are several', () => {
    const agentOf = (turn: number) => ['', 'Writer', 'Checker'][turn];
    expect(shown([span('agent_turn', 'implementation_1', 0, 10), span('agent_turn', 'implementation_2', 10, 12)], { ...idle, agentOf }).steps).toEqual(['Writer: 0+10', 'Checker: 10+2']);
  });

  it('counts only the present attempt', () => {
    expect(shown([span('agent_turn', 'implementation_1', 0, 10), span('agent_turn', 'implementation_1', 100, 103)], { ...idle, since: T + 50_000 }).steps).toEqual(['Turn 1: 0+3']);
  });

  it('puts the cost of a turn beside it, and that of the summary nowhere', () => {
    const { steps } = timelineOf(
      [span('agent_turn', 'implementation_1', 0, 10), span('agent_turn', 'test_2', 10, 12)],
      [spent(1, 0.5, { sub_agent: 'implementation' }), spent(1, 9, { sub_agent: 'oversight' }), spent(2, 0.1, { sub_agent: 'test' })], idle,
    );
    expect(steps.map((s) => s.cost)).toEqual([0.5, 0.1]);
  });
});
