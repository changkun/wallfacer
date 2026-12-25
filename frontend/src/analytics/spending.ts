// The rows of the cost tables.
import { ACTIVITY, FAILURE, labelOf, TASK_STATUS } from '../lib/labels';
import { count, exactCost } from '../lib/format';
import { UNATTRIBUTED, type ChatGroup, type Spending, type Usage } from './answers';
import type { FigureRow } from './FigureTable.vue';

export const USAGE_COLUMNS = ['Cost', 'Input', 'Output', 'Cache read', 'Cache written'] as const;

export const CHAT_COLUMNS = [...USAGE_COLUMNS, 'Rounds', 'Trend'] as const;

export const usageCells = (u: Usage): string[] => [
  exactCost(u.cost_usd), count(u.input_tokens), count(u.output_tokens), count(u.cache_read_tokens), count(u.cache_creation_tokens),
];

export const totalOf = (s: Spending): Usage => ({
  cost_usd: s.total_cost_usd, input_tokens: s.total_input_tokens, output_tokens: s.total_output_tokens,
  cache_read_tokens: s.total_cache_read_tokens, cache_creation_tokens: s.total_cache_creation_tokens, count: s.task_count,
});

export const usedNothing = (u: Usage) => !(u.cost_usd || u.input_tokens || u.output_tokens || u.cache_read_tokens || u.cache_creation_tokens);

function rows(of: Partial<Record<string, Usage>>, row: (key: string, u: Usage) => Omit<FigureRow, 'key' | 'cells'>): FigureRow[] {
  return Object.entries(of)
    .filter((entry): entry is [string, Usage] => !!entry[1] && !usedNothing(entry[1]))
    .sort(([a, x], [b, y]) => Number(a === UNATTRIBUTED) - Number(b === UNATTRIBUTED) || y.cost_usd - x.cost_usd)
    .map(([key, u]) => ({ key, cells: usageCells(u), ...row(key, u) }));
}

export const byWork = (s: Spending) => rows(s.by_activity, (key) => (key === UNATTRIBUTED
  ? { name: 'Not recorded', about: 'Earlier versions did not record what an agent worked on.' }
  : { name: labelOf(ACTIVITY, key) }));

export const byStatus = (s: Spending) => rows(s.by_status, (key) => {
  const status = (TASK_STATUS as Record<string, { label: string; tone: FigureRow['tone'] } | undefined>)[key];
  return key === UNATTRIBUTED ? { name: 'Chats' } : { name: status?.label ?? 'Other', tone: status?.tone ?? 'neutral' };
});

export const byFolder = (s: Spending) => rows(s.by_workspace, (key) => (key === UNATTRIBUTED
  ? { name: 'No folder', about: 'Chats, and tasks that have no working copy.' }
  : { name: key.split('/').filter(Boolean).at(-1) ?? key, about: key }));

export function failures(s: Spending): FigureRow[] {
  return Object.entries(s.by_failure_category)
    .sort(([, x], [, y]) => y.count - x.count)
    .map(([key, u]) => ({ key, name: labelOf(FAILURE, key), cells: [count(u.count), exactCost(u.cost_usd)] }));
}

export interface ChatRow extends FigureRow { costs: number[] }

/** The open workspace, and all others together, because the server has no names for them. */
export function chats(s: Spending): ChatRow[] {
  const groups = Object.entries(s.agent_sessions).filter(([, g]) => g.timeline.length);
  const row = (name: string, of: ChatGroup[], about?: string): ChatRow => {
    const sum = (field: keyof Usage) => of.reduce((n, g) => n + g.usage[field], 0);
    const usage: Usage = {
      cost_usd: sum('cost_usd'), input_tokens: sum('input_tokens'), output_tokens: sum('output_tokens'),
      cache_read_tokens: sum('cache_read_tokens'), cache_creation_tokens: sum('cache_creation_tokens'), count: sum('count'),
    };
    const rounds = of.flatMap((g) => g.timeline).sort((a, b) => Date.parse(a.timestamp) - Date.parse(b.timestamp));
    return { key: name, name, about, costs: rounds.map((r) => r.cost_usd), cells: [...usageCells(usage), count(usage.count), ''] };
  };
  const open = groups.filter(([key, g]) => g.label !== key).map(([, g]) => row(g.label, [g], g.paths?.join('\n')));
  const others = groups.filter(([key, g]) => g.label === key).map(([, g]) => g);
  return others.length ? [...open, row('Other workspaces', others)] : open;
}
