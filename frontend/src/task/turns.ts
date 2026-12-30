// The turns of a task: which agent worked in one, and what it cost.
import type { TaskRecord, TurnUsageRecord } from '../api/types';
import type { StepRun } from '../api/types.gen';
import { t } from '../i18n';
import { instant } from '../lib/format';

/** What else is used for a task, such as its title, is no turn. */
const IN_TURNS = ['implementation', 'hook', 'test', 'testing'];

/** Whether a step is the work of an agent of a hook, which the server names after it. */
export const isOfHook = (step: Pick<StepRun, 'agent'>) => step.agent.startsWith('hook-');

/**
 * What each turn cost, in dollars. since is when the present attempt began; an earlier one has turns with the same numbers.
 * A reviewer has a turn of its own, and in earlier versions had none.
 */
export function costOfTurns(usage: readonly TurnUsageRecord[], since: number, steps: TaskRecord['steps'] = []): Map<number, number> {
  const isTurn = (u: TurnUsageRecord) => !u.sub_agent || IN_TURNS.includes(u.sub_agent) || (u.sub_agent === 'review' && steps.some((s) => s.turn === u.turn && isOfHook(s)));
  const all = new Map<number, number>();
  for (const u of usage) {
    if (instant(u.timestamp) >= since && isTurn(u)) all.set(u.turn, (all.get(u.turn) ?? 0) + u.cost_usd);
  }
  return all;
}

/** The name of the agent in a turn, where more than one has worked on the task; else ''. Hooks do not count, but have their name. */
export function agentOfTurn(task: Pick<TaskRecord, 'steps'>, turn: number): string {
  const steps = task.steps ?? [];
  const step = steps.find((s) => s.turn === turn);
  return step && (isOfHook(step) || steps.some((s) => s.agent !== step.agent && !isOfHook(s))) ? step.name || step.agent : '';
}

/** What a turn is called, wherever it has a line. In a workflow the agent says more than the number. */
export const turnName = (turn: number | undefined, { test, agent }: { test: boolean; agent: string }) => agent || (test ? t('Test') : turn === undefined ? t('Turn') : t('Turn {0}', turn));
