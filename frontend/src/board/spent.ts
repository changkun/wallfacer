// What the tasks of a group have cost, as the tooltip of their number.
import type { TaskUsage } from '../api/types';
import { t } from '../i18n';
import { cost, count } from '../lib/format';
import { inputTokens } from '../task/notes';
import type { Placed } from './placed';

export function spentOn(cards: readonly Placed[]): string | undefined {
  const sum = (of: (usage: TaskUsage) => number) => cards.reduce((n, { task }) => n + (task ? of(task.usage) : 0), 0);
  const total = sum((u) => u.cost_usd);
  return total ? t('{0}: {1} tokens in, {2} out', cost(total), count(sum(inputTokens)), count(sum((u) => u.output_tokens))) : undefined;
}
