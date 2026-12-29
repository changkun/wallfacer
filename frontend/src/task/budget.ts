// What a task has used, beside the budget that a person has given it. Nothing is stopped by a
// budget. One that is used up is shown in the color of a warning.
import type { Task } from '../api/types';
import { amount, cost, tokens } from '../lib/format';
import { inputTokens } from './notes';
import { usedInAll } from './parts';

export interface UsedPart {
  of: 'time' | 'cost' | 'tokens';
  text: string;
  /** Up to 1, which is all of it. */
  share: number;
  over: boolean;
}

/** What is used of each part that the budget has. */
export function usedOf(task: Pick<Task, 'budget' | 'worked_ms' | 'usage' | 'parts'>): UsedPart[] {
  const { budget = {} } = task;
  const { usage, worked_ms } = usedInAll(task);
  const part = (of: UsedPart['of'], used: number, most: number | undefined, text: (n: number) => string, unit = ''): UsedPart[] =>
    (most ? [{ of, text: `${text(used)} of ${text(most)}${unit}`, share: Math.min(1, used / most), over: used >= most }] : []);
  return [
    ...part('time', Math.floor(worked_ms / 60_000), budget.minutes, String, ' min'),
    ...part('cost', usage.cost_usd, budget.cost_usd, cost),
    ...part('tokens', inputTokens(usage), budget.tokens, tokens, ' tokens'),
  ];
}

/** "45 min, $5": the budget that a person sets, or '' for none. */
export const budgetInWords = (minutes: number | '', usd: number | '') => [minutes && `${minutes} min`, usd && amount(usd)].filter(Boolean).join(', ');
