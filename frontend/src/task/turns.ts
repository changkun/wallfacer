// The turns of a task: which agent worked in one, and what it cost.
import type { TaskRecord, TurnUsageRecord } from '../api/types';
import { instant } from '../lib/format';

/** What else is used for a task, such as its title, is no turn. */
const IN_TURNS = ['implementation', 'test', 'testing'];

/** What each turn cost, in dollars. since is when the present attempt began; an earlier one has turns with the same numbers. */
export function costOfTurns(usage: readonly TurnUsageRecord[], since: number): Map<number, number> {
  const all = new Map<number, number>();
  for (const u of usage) {
    if (instant(u.timestamp) >= since && (!u.sub_agent || IN_TURNS.includes(u.sub_agent))) all.set(u.turn, (all.get(u.turn) ?? 0) + u.cost_usd);
  }
  return all;
}

/** The name of the agent in a turn, where more than one has worked on the task; else ''. */
export function agentOfTurn(task: Pick<TaskRecord, 'steps'>, turn: number): string {
  const steps = task.steps ?? [];
  const step = steps.find((s) => s.turn === turn);
  return step && steps.some((s) => s.agent !== step.agent) ? step.name || step.agent : '';
}

/** What a turn is called, wherever it has a line. In a workflow the agent says more than the number. */
export const turnName = (turn: number | undefined, { test, agent }: { test: boolean; agent: string }) => agent || (test ? 'Test' : `Turn ${turn ?? ''}`.trim());
