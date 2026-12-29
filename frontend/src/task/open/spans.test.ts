import { describe, expect, it } from 'vitest';
import type { SpanResult, TurnUsageRecord } from '../../api/types';
import type { LandingStep, Merge } from '../../api/types.gen';
import { LANDING_STEP } from '../../lib/labels';
import { timelineOf } from './spans';

const T = Date.parse('2026-12-25T10:00:00Z');
const at = (s: number) => new Date(T + s * 1000).toISOString();
const span = (phase: string, label: string, from: number, to?: number): SpanResult => ({
  phase, label, started_at: at(from), ended_at: to === undefined ? '0001-01-01T00:00:00Z' : at(to), duration_ms: to === undefined ? 0 : (to - from) * 1000,
});
const spent = (turn: number, cost_usd: number, over: Partial<TurnUsageRecord> = {}): TurnUsageRecord => ({
  turn, timestamp: at(turn), input_tokens: 0, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_tokens: 0, cost_usd, ...over,
});
const idle: Parameters<typeof timelineOf>[2] = { now: T + 10_000_000, working: false, since: 0, agentOf: () => '', task: {} };
const shown = (spans: SpanResult[], around = idle, usage: TurnUsageRecord[] = []) => {
  const { steps, working } = timelineOf(spans, usage, around);
  return { steps: steps.map((s) => `${s.name}: ${s.offset / 1000}+${s.ms / 1000}`), working: working / 1000 };
};

describe('the time of a task', () => {
  it('names every step and leaves out what is inside another', () => {
    expect(shown([
      span('worktree_setup', 'worktree_setup', 0, 2), span('board_context', 'board_context_1', 2, 2), span('agent_turn', 'implementation_1', 2, 12),
      span('container_run', 'implementation', 2, 12), span('container_run', 'oversight', 12, 15), span('agent_turn', 'test_2', 15, 20),
      span('container_run', 'testing', 15, 20), span('worktree_cleanup', 'worktree_cleanup', 20, 21),
    ])).toEqual({
      steps: ['Set up the working copy: 0+2', 'Turn 1: 2+10', 'Summary: 12+3', 'Test: 15+5', 'Remove the working copy: 20+1'],
      working: 21,
    });
  });

  it('has the hooks by their names', () => {
    expect(shown([span('worktree_setup', 'worktree_setup', 0, 2), span('hook', 'npm ci', 2, 30), span('hook', 'Generate', 30, 30.01), span('agent_turn', 'implementation_1', 30, 40), span('agent_turn', 'agent_turn_2', 40, 50), span('container_run', 'hook', 40, 50)], { ...idle, agentOf: (turn) => ['', '', 'Look for leaks'][turn] }).steps)
      .toEqual(['Set up the working copy: 0+2', 'npm ci: 2+28', 'Turn 1: 30+10', 'Look for leaks: 40+10']);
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

  it('has no row for what was over at once, except for a turn', () => {
    expect(shown([span('worktree_setup', 'worktree_setup', 0, 0.02), span('agent_turn', 'implementation_1', 1, 1.02), span('worktree_cleanup', 'worktree_cleanup', 2, 2.06)]))
      .toEqual({ steps: ['Turn 1: 0.02+0.02', 'Remove the working copy: 0.04+0.06'], working: 0.1 });
  });

  it('puts the cost of a turn beside it, and that of the summary nowhere', () => {
    const { steps } = timelineOf(
      [span('agent_turn', 'implementation_1', 0, 10), span('agent_turn', 'test_2', 10, 12)],
      [spent(1, 0.5, { sub_agent: 'implementation' }), spent(1, 9, { sub_agent: 'oversight' }), spent(2, 0.1, { sub_agent: 'test' })], idle,
    );
    expect(steps.map((s) => s.cost)).toEqual([0.5, 0.1]);
  });

  it('has a review once: as a turn, or as the agent that it was in earlier versions', () => {
    const review = span('container_run', 'review', 11, 19);
    const steps = [{ agent: 'hook-review', name: 'Review', turn: 2, started: '' }];
    const paid = [spent(1, 0.5, { sub_agent: 'implementation' }), spent(2, 0.3, { sub_agent: 'review' })];
    const now = timelineOf([span('agent_turn', 'agent_turn_1', 0, 10), span('agent_turn', 'agent_turn_2', 10, 20), review], paid, { ...idle, task: { ...idle.task, steps } });
    expect(now.steps.map((s) => [s.kind, s.cost])).toEqual([['agent', 0.5], ['agent', 0.3]]);
    const before = timelineOf([span('agent_turn', 'implementation_1', 0, 10), review], paid, idle);
    expect(before.steps.map((s) => [s.name, s.cost])).toEqual([['Turn 1', 0.5], ['Review', undefined]]);
  });
});

describe('the landing of a task', () => {
  // The names of the steps are those of the server, and a test of the runner says that they are its spans.
  const STEPS = (Object.keys(LANDING_STEP) as LandingStep[]);
  /** A landing from a second on, with how long its steps took. A step without a time has taken a millisecond. */
  function landing(from: number, took: Partial<Record<LandingStep, number>>, steps: string[] = [...STEPS, 'cleanup']): SpanResult[] {
    let now = from;
    return steps.map((step) => {
      const began = now;
      now += took[step as LandingStep] ?? 0.001;
      return span('commit', step, began, now);
    });
  }
  const landed = (s: number, over: Partial<Merge> = {}): Merge => ({ at: at(s), commits: { '/srv/app': 'abc' }, ...over });
  const names = (spans: SpanResult[], task: typeof idle.task) => timelineOf(spans, [], { ...idle, task }).steps.map((s) => s.name);

  it('is one row, however many steps it has', () => {
    const { steps, working } = timelineOf([span('agent_turn', 'implementation_1', 0, 56), ...landing(100, { commit: 1.4, base: 0.335, rebase: 0.25 })], [], { ...idle, task: { merges: [landed(103)] } });
    expect(steps.map((s) => s.name)).toEqual(['Turn 1', 'Commit and merge']);
    expect(steps[1]).toMatchObject({ offset: 56_000, kind: 'git' });
    expect(steps[1].ms).toBe(1988);
    expect(working).toBe(57_988);
  });

  it('is named by what came of it', () => {
    expect(names(landing(0, { commit: 1.4, base: 0.3 }), {})).toEqual(['Check for changes']);
    expect(names(landing(0, { commit: 1.4 }), { merges: [landed(2)] })).toEqual(['Commit and merge']);
    expect(names(landing(0, { commit: 1.4, publish: 0.9 }), { merges: [landed(3)] })).toEqual(['Commit and push']);
    // A conflict went back to the agent.
    expect(names(landing(0, { commit: 1.4 }, ['commit', 'base', 'rebase']), {})).toEqual(['Commit']);
  });

  it('is another one each time that the work was accepted', () => {
    const pull = { id: 'p', number: 7, url: '', merged: 'def' };
    expect(names([
      ...landing(0, { commit: 1, publish: 2 }, ['commit', 'base', 'rebase', 'publish']), ...landing(500, { base: 1 }), ...landing(900, { commit: 1 }),
    ], { merges: [landed(502, { pulls: { '/srv/app': pull } })] })).toEqual(['Commit and push', 'Merge the pull request', 'Check for changes']);
  });

  it('is named by its commits in a task of an earlier version', () => {
    expect(names([span('commit', 'stage', 0, 9), span('commit', 'rebase_merge', 9, 10), span('commit', 'cleanup', 10, 11)], { commit_hashes: { '/srv/app': 'abc' } })).toEqual(['Commit and merge']);
  });

  it('leaves out the time in which it waits for its turn', () => {
    const waits = [span('commit', 'commit', 0, 2), span('commit', 'base', 600, 601), span('commit', 'here', 601, 602)];
    expect(shown([...waits, span('worktree_cleanup', 'worktree_cleanup', 602, 603)], { ...idle, task: { merges: [landed(604)] } }))
      .toEqual({ steps: ['Commit and merge: 0+4', 'Remove the working copy: 4+1'], working: 5 });
  });

  it('grows while it goes on, and says when it was broken off', () => {
    const open = [span('commit', 'commit', 0, 2), span('commit', 'base', 2, 2.01), span('commit', 'check', 3)];
    expect(timelineOf(open, [], { ...idle, now: T + 9000, working: true }).steps).toMatchObject([{ ms: 8010, running: true, broken: false }]);
    expect(timelineOf(open, [], idle).steps).toMatchObject([{ running: false, broken: true }]);
  });
});
