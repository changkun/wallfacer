// What became of the work that money was spent on, in the order in which a bar has it, from
// the bottom.
import type { StatsResponse } from '../api/types.gen';
import { t } from '../i18n';
import { cost, count } from '../lib/format';
import { MERGED, TASK_STATUS } from '../lib/labels';
import type { Part } from './days';
import type { Tile } from './FigureTiles.vue';

interface Outcome extends Part { id: string; about?: string }

export const OUTCOMES: Outcome[] = [
  { id: 'merged', name: MERGED.label, color: 'var(--purple)' },
  { id: 'waiting', name: TASK_STATUS.waiting.label, color: 'var(--warn)' },
  { id: 'working', name: TASK_STATUS.in_progress.label, color: 'var(--run)' },
  { id: 'failed', name: TASK_STATUS.failed.label, color: 'var(--err)' },
  { id: 'dropped', name: TASK_STATUS.cancelled.label, color: 'var(--ink-4)' },
  { id: 'other', name: t('Other'), color: 'color-mix(in srgb, var(--ink-4) 45%, var(--bg-card))', about: t('Chats, notes, and tasks without changes') },
];

/** The tasks that money was spent on, without those that had nothing to merge. */
export const tasksOf = (s: StatsResponse) => Object.entries(s.by_outcome).reduce((sum, [id, u]) => (id === 'other' ? sum : sum + u.count), 0);

/** How many tasks came to what, and what they cost. An outcome that nothing has is left out. */
export const outcomeTiles = (s: StatsResponse): Tile[] => OUTCOMES.flatMap(({ id, name, color, about }) => {
  const u = s.by_outcome[id];
  if (!u?.cost_usd) return [];
  return [id === 'other' ? { name, color, exact: about, value: cost(u.cost_usd) } : { name, color, value: count(u.count), note: cost(u.cost_usd) }];
});

/** The days of the chart, each with the cost of every outcome. */
export const outcomeDays = (s: StatsResponse) => s.daily_usage.map((d) => ({
  date: d.date, value: d.cost_usd, parts: OUTCOMES.map((o) => d.by_outcome[o.id] ?? 0),
}));
