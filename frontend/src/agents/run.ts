// How the agents of a workflow do in a task, for its drawing.
import type { TaskRecord, TurnUsageRecord } from '../api/types';
import { t, tn } from '../i18n';
import { cost, duration, instant } from '../lib/format';
import { STEP_OUTCOME, type Glyph } from '../lib/labels';
import { attemptStart } from '../task/open/events';
import { isWorking } from '../lib/taskStatus';
import { costOfTurns } from '../task/turns';

export interface AgentState {
  label: string;
  glyph: Glyph;
  working: boolean;
  /** Its turns, how long they took and what they cost. */
  numbers: string;
}

/** By the short name of the agent. One that has not begun is not there. */
export function statesOf(task: TaskRecord, usage: readonly TurnUsageRecord[], now: number): Record<string, AgentState> {
  const costs = costOfTurns(usage, attemptStart(task), task.steps);
  const all: Record<string, AgentState> = {};
  for (const agent of new Set((task.steps ?? []).map((s) => s.agent))) {
    const turns = task.steps!.filter((s) => s.agent === agent);
    const last = turns.at(-1)!;
    const working = !last.outcome && isWorking(task);
    const took = turns.reduce((sum, s) => {
      const end = s.ended ? instant(s.ended) : working ? now : NaN;
      return sum + (Math.max(0, end - instant(s.started)) || 0);
    }, 0);
    const paid = turns.reduce((sum, s) => sum + (costs.get(s.turn) ?? 0), 0);
    all[agent] = {
      ...working ? { label: t('Working'), glyph: 'run' as const } : STEP_OUTCOME[last.outcome || 'stopped'], working,
      numbers: [turns.length > 1 && tn(turns.length, '{0} turn', '{0} turns'), took >= 1000 && duration(Math.floor(took / 1000) * 1000), paid && cost(paid)].filter(Boolean).join(' · '),
    };
  }
  return all;
}
