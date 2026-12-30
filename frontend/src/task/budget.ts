// What a task has used, beside the budget that a person has given it. Nothing is stopped by a
// budget. One that is used up is shown in the color of a warning.
import type { Task } from '../api/types';
import { t } from '../i18n';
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
  const part = (of: UsedPart['of'], used: number, most: number | undefined, text: (used: number, most: number) => string): UsedPart[] =>
    (most ? [{ of, text: text(used, most), share: Math.min(1, used / most), over: used >= most }] : []);
  return [
    ...part('time', Math.floor(worked_ms / 60_000), budget.minutes, (n, most) => t('{0} of {1} min', n, most)),
    ...part('cost', usage.cost_usd, budget.cost_usd, (n, most) => t('{0} of {1}', cost(n), cost(most))),
    ...part('tokens', inputTokens(usage), budget.tokens, (n, most) => t('{0} of {1} tokens', tokens(n), tokens(most))),
  ];
}

/** "45 min, $5": the budget that a person sets, or '' for none. */
export const budgetInWords = (minutes: number | '', usd: number | '') => [minutes && t('{0} min', minutes), usd && amount(usd)].filter(Boolean).join(t(', '));
